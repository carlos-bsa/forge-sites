// Package share puts one local site on the internet for people outside the
// team (a client, a designer), through a Cloudflare quick tunnel.
//
// cloudflared opens an outbound tunnel to a random https://<words>.trycloudflare.com
// address and sends its visitors to a small proxy here. The proxy asks the
// site at its .test address (Host header and all), so WordPress sees an
// ordinary local request and nothing in the database changes. On the way
// back it swaps the .test address for the public one in pages, CSS, JS,
// JSON, redirects and cookies; on the way in it swaps it back in form
// posts. Only that one site is reachable: other .test sites, Adminer and
// Mailpit are not.
package share

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/subtle"
	"crypto/tls"
	"encoding/hex"
	"fmt"
	"io"
	"mime"
	"net"
	"net/http"
	"net/http/httputil"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// maxRewrite is the largest text body that is rewritten; bigger ones pass
// through as they are.
const maxRewrite = 32 << 20

// Proxy serves one shared site.
type Proxy struct {
	origin   *url.URL // the site's own address: https://acme.test or http://acme.test:8080
	password string   // "" = open to anyone with the link
	token    string   // the cookie a visitor gets after a ?forgesites_key= link (the QR code)
	rp       *httputil.ReverseProxy
}

// NewProxy proxies to the site at siteURL. Requests go to 127.0.0.1 on the
// URL's port, so .test DNS isn't needed inside WSL.
func NewProxy(siteURL, password string) (*Proxy, error) {
	u, err := url.Parse(strings.TrimSuffix(siteURL, "/"))
	if err != nil || u.Host == "" {
		return nil, fmt.Errorf("the site's address %q can't be shared", siteURL)
	}
	u.Path = ""
	p := &Proxy{origin: u, password: password, token: randomToken()}
	port := u.Port()
	if port == "" {
		port = map[string]string{"https": "443", "http": "80"}[u.Scheme]
	}
	upstream := net.JoinHostPort("127.0.0.1", port)
	tr := &http.Transport{
		DialContext: func(ctx context.Context, network, _ string) (net.Conn, error) {
			var d net.Dialer
			return d.DialContext(ctx, network, upstream)
		},
		// The local CA signs the site; this only ever talks to 127.0.0.1.
		TLSClientConfig:       &tls.Config{ServerName: u.Hostname(), InsecureSkipVerify: true}, //nolint:gosec
		ResponseHeaderTimeout: 5 * time.Minute,
		DisableCompression:    true,
		MaxIdleConnsPerHost:   16,
	}
	p.rp = &httputil.ReverseProxy{
		Rewrite:        p.rewriteRequest,
		Transport:      tr,
		ModifyResponse: p.rewriteResponse,
		ErrorHandler: func(w http.ResponseWriter, r *http.Request, err error) {
			http.Error(w, "The shared site isn't answering on the developer's computer right now.", http.StatusBadGateway)
		},
	}
	return p, nil
}

// Origin is the site's own address.
func (p *Proxy) Origin() string { return p.origin.String() }

func (p *Proxy) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if p.password != "" {
		// A ?forgesites_key=<password> link (the app's QR code) logs a phone in
		// without typing: it gets a cookie and the same page without the key.
		if key := r.URL.Query().Get(KeyParam); key != "" {
			if !same(key, p.password) {
				http.Error(w, "This link's password is wrong; the site may have been shared again.", http.StatusUnauthorized)
				return
			}
			http.SetCookie(w, &http.Cookie{Name: cookieName, Value: p.token, Path: "/", HttpOnly: true, Secure: true, SameSite: http.SameSiteLaxMode})
			q := r.URL.Query()
			q.Del(KeyParam)
			to := *r.URL
			to.RawQuery = q.Encode()
			http.Redirect(w, r, to.RequestURI(), http.StatusFound)
			return
		}
		c, err := r.Cookie(cookieName)
		_, pass, ok := r.BasicAuth()
		if !(err == nil && same(c.Value, p.token)) && !(ok && same(pass, p.password)) {
			w.Header().Set("WWW-Authenticate", `Basic realm="Shared from ForgeSites (any user name)"`)
			http.Error(w, "This site needs the password it was shared with.", http.StatusUnauthorized)
			return
		}
	}
	p.rp.ServeHTTP(w, r)
}

// public is the address the visitor used: https://<host>.
func public(r *http.Request) string {
	host := r.Header.Get("X-Forwarded-Host")
	if host == "" {
		host = r.Host
	}
	return "https://" + host
}

func (p *Proxy) rewriteRequest(pr *httputil.ProxyRequest) {
	in := pr.In
	pub := public(in)
	pr.Out.URL.Scheme = p.origin.Scheme
	pr.Out.URL.Host = p.origin.Host
	pr.Out.Host = p.origin.Host
	pr.SetXForwarded()
	pr.Out.Header.Del("Accept-Encoding") // plain bodies, so they can be rewritten
	pr.Out.Header.Del("Authorization")   // the share password isn't the site's business
	if cs := pr.Out.Cookies(); len(cs) > 0 {
		pr.Out.Header.Del("Cookie")
		for _, c := range cs {
			if c.Name != cookieName {
				pr.Out.AddCookie(c)
			}
		}
	}
	back := strings.NewReplacer(pub, p.origin.String())
	for _, h := range []string{"Origin", "Referer"} {
		if v := pr.Out.Header.Get(h); v != "" {
			pr.Out.Header.Set(h, back.Replace(v))
		}
	}
	// Form posts and JSON (the block editor, REST) carry the public address
	// back; store the .test one, as if the developer had typed it.
	if in.Body != nil && in.ContentLength > 0 && in.ContentLength <= maxRewrite && formLike(in.Header.Get("Content-Type")) {
		body, err := io.ReadAll(in.Body)
		if err == nil {
			body = []byte(newReplacer(pub, p.origin.String(), hostOf(pub), p.origin.Host).Replace(string(body)))
			pr.Out.Body = io.NopCloser(bytes.NewReader(body))
			pr.Out.ContentLength = int64(len(body))
			pr.Out.Header.Set("Content-Length", strconv.Itoa(len(body)))
		}
	}
}

func (p *Proxy) rewriteResponse(resp *http.Response) error {
	pub := public(resp.Request)
	// resp.Request is the outgoing request; its Header has X-Forwarded-Host.
	rep := p.replacer(pub)
	h := resp.Header
	if loc := h.Get("Location"); loc != "" {
		h.Set("Location", rep.Replace(loc))
	}
	if links := h.Values("Link"); len(links) > 0 {
		h.Del("Link")
		for _, l := range links {
			h.Add("Link", rep.Replace(l))
		}
	}
	if cookies := h.Values("Set-Cookie"); len(cookies) > 0 {
		h.Del("Set-Cookie")
		for _, c := range cookies {
			h.Add("Set-Cookie", cookieDomain.ReplaceAllString(c, ""))
		}
	}
	h.Set("X-Robots-Tag", "noindex, nofollow")
	h.Del("Strict-Transport-Security")
	if !textLike(h.Get("Content-Type")) || h.Get("Content-Encoding") != "" || resp.ContentLength > maxRewrite {
		return nil
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxRewrite+1))
	resp.Body.Close()
	if err != nil {
		return err
	}
	if len(body) > maxRewrite {
		return fmt.Errorf("response too big to rewrite")
	}
	out := []byte(rep.Replace(string(body)))
	resp.Body = io.NopCloser(bytes.NewReader(out))
	resp.ContentLength = int64(len(out))
	h.Set("Content-Length", strconv.Itoa(len(out)))
	return nil
}

// KeyParam carries the password in a share link made for a phone.
const KeyParam = "forgesites_key"

const cookieName = "forgesites_share"

func same(a, b string) bool { return subtle.ConstantTimeCompare([]byte(a), []byte(b)) == 1 }

func randomToken() string {
	b := make([]byte, 24)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

// cookieDomain drops a cookie's Domain (set for acme.test or .acme.test, as
// multisite does), so the browser keeps it for the public host.
var cookieDomain = regexp.MustCompile(`(?i);\s*domain=[^;]*`)

func (p *Proxy) replacer(pub string) *strings.Replacer {
	return newReplacer(p.origin.String(), pub, p.origin.Host, hostOf(pub))
}

// newReplacer swaps one address for another in every form it appears in
// page output: with either scheme, protocol-relative, JSON-escaped (\/\/)
// and URL-encoded (%2F%2F). fromHost may carry a port; the bare host (no
// port) is swapped too when the port is the scheme's default.
func newReplacer(from, to, fromHost, toHost string) *strings.Replacer {
	fu, _ := url.Parse(from)
	tu, _ := url.Parse(to)
	hosts := []string{fromHost}
	if fu != nil && fu.Port() == "" {
		// acme.test also appears as acme.test:443 or :80 now and then.
		hosts = []string{fromHost + ":443", fromHost + ":80", fromHost}
	}
	scheme := "https"
	if tu != nil && tu.Scheme != "" {
		scheme = tu.Scheme
	}
	var pairs []string
	add := func(prefix, h, to string) { pairs = append(pairs, prefix+h, prefix+to) }
	for _, h := range hosts {
		enc := strings.ReplaceAll(h, ":", "%3A") // urlencode() turns the port's colon into %3A
		encTo := strings.ReplaceAll(toHost, ":", "%3A")
		for _, s := range []string{"https", "http"} {
			for _, sep := range []string{"://", `:\/\/`} {
				pairs = append(pairs, s+sep+h, scheme+sep+toHost)
			}
			for _, sep := range []string{"%3A%2F%2F", "%3a%2f%2f"} {
				pairs = append(pairs, s+sep+enc, scheme+sep+encTo, s+sep+h, scheme+sep+encTo)
			}
		}
	}
	for _, h := range hosts {
		add("//", h, toHost)
		add(`\/\/`, h, toHost)
		encTo := strings.ReplaceAll(toHost, ":", "%3A")
		pairs = append(pairs, "%2F%2F"+strings.ReplaceAll(h, ":", "%3A"), "%2F%2F"+encTo, "%2F%2F"+h, "%2F%2F"+encTo)
	}
	return strings.NewReplacer(pairs...)
}

func hostOf(u string) string {
	if p, err := url.Parse(u); err == nil {
		return p.Host
	}
	return u
}

func mediaType(ct string) string {
	t, _, err := mime.ParseMediaType(ct)
	if err != nil {
		return strings.ToLower(strings.TrimSpace(strings.SplitN(ct, ";", 2)[0]))
	}
	return t
}

func textLike(ct string) bool {
	t := mediaType(ct)
	return strings.HasPrefix(t, "text/") || strings.Contains(t, "json") || strings.Contains(t, "javascript") ||
		strings.Contains(t, "xml") || t == "image/svg+xml"
}

func formLike(ct string) bool {
	t := mediaType(ct)
	return t == "application/x-www-form-urlencoded" || strings.Contains(t, "json")
}
