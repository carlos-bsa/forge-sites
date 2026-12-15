package share

import (
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestProxyRewrites(t *testing.T) {
	var gotHost, gotBody, gotReferer, gotAuth, gotCookie string
	site := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotHost, gotReferer, gotAuth, gotCookie = r.Host, r.Header.Get("Referer"), r.Header.Get("Authorization"), r.Header.Get("Cookie")
		b, _ := io.ReadAll(r.Body)
		gotBody = string(b)
		origin := "https://" + r.Host
		switch r.URL.Path {
		case "/go":
			http.Redirect(w, r, origin+"/wp-admin/", http.StatusFound)
		case "/json":
			w.Header().Set("Content-Type", "application/json")
			io.WriteString(w, `{"link":"`+strings.ReplaceAll(origin, "/", `\/`)+`\/about\/"}`)
		case "/img.png":
			w.Header().Set("Content-Type", "image/png")
			io.WriteString(w, origin) // binary: left alone
		default:
			http.SetCookie(w, &http.Cookie{Name: "wordpress_test", Value: "1", Domain: ".acme.test", Path: "/"})
			w.Header().Set("Content-Type", "text/html; charset=UTF-8")
			io.WriteString(w, `<a href="`+origin+`/about/">a</a> <img src="//`+r.Host+`/x.png"> <a href="http://`+r.Host+`/b">b</a> <a href="https://other.test/">c</a> `+
				`<a href="/wp-login.php?redirect_to=https%3A%2F%2F`+r.Host+`%2Fwp-admin%2F">d</a>`)
		}
	}))
	defer site.Close()
	port := site.URL[strings.LastIndex(site.URL, ":")+1:]
	siteHost := "acme.test:" + port

	p, err := NewProxy("https://"+siteHost+"/", "")
	if err != nil {
		t.Fatal(err)
	}
	front := httptest.NewServer(p)
	defer front.Close()
	pub := "https://abc-def.trycloudflare.com"
	get := func(method, path, body string, hdr map[string]string) *http.Response {
		req, _ := http.NewRequest(method, front.URL+path, strings.NewReader(body))
		req.Host = "abc-def.trycloudflare.com"
		for k, v := range hdr {
			req.Header.Set(k, v)
		}
		c := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
		resp, err := c.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		return resp
	}

	resp := get("GET", "/", "", nil)
	b, _ := io.ReadAll(resp.Body)
	html := string(b)
	if gotHost != siteHost {
		t.Errorf("site got Host %q, want %q", gotHost, siteHost)
	}
	for _, want := range []string{pub + "/about/", `src="//abc-def.trycloudflare.com/x.png"`, pub + "/b", "https://other.test/",
		"redirect_to=https%3A%2F%2Fabc-def.trycloudflare.com%2Fwp-admin"} {
		if !strings.Contains(html, want) {
			t.Errorf("page lacks %q:\n%s", want, html)
		}
	}
	if strings.Contains(html, "acme.test") {
		t.Errorf("page still has acme.test:\n%s", html)
	}
	if c := resp.Header.Get("Set-Cookie"); strings.Contains(strings.ToLower(c), "domain") || !strings.Contains(c, "wordpress_test=1") {
		t.Errorf("cookie = %q", c)
	}
	if resp.Header.Get("X-Robots-Tag") == "" {
		t.Error("no X-Robots-Tag")
	}

	resp = get("GET", "/go", "", nil)
	if loc := resp.Header.Get("Location"); loc != pub+"/wp-admin/" {
		t.Errorf("Location = %q", loc)
	}
	resp = get("GET", "/json", "", nil)
	b, _ = io.ReadAll(resp.Body)
	if want := `https:\/\/abc-def.trycloudflare.com\/about\/`; !strings.Contains(string(b), want) {
		t.Errorf("json = %s", b)
	}
	resp = get("GET", "/img.png", "", nil)
	b, _ = io.ReadAll(resp.Body)
	if !strings.Contains(string(b), "acme.test") {
		t.Errorf("binary body was changed: %s", b)
	}

	form := url.Values{"url": {pub + "/about/"}}.Encode()
	get("POST", "/save", form, map[string]string{"Content-Type": "application/x-www-form-urlencoded", "Referer": pub + "/wp-admin/"})
	want := url.Values{"url": {"https://" + siteHost + "/about/"}}.Encode()
	if gotBody != want {
		t.Errorf("site got body %q, want %q", gotBody, want)
	}
	if gotReferer != "https://"+siteHost+"/wp-admin/" {
		t.Errorf("site got Referer %q", gotReferer)
	}

	// With a password.
	p2, _ := NewProxy("https://"+siteHost, "s3cret")
	front2 := httptest.NewServer(p2)
	defer front2.Close()
	r, _ := http.Get(front2.URL + "/")
	if r.StatusCode != http.StatusUnauthorized || r.Header.Get("WWW-Authenticate") == "" {
		t.Errorf("no password: %s", r.Status)
	}
	req, _ := http.NewRequest("GET", front2.URL+"/", nil)
	req.SetBasicAuth("client", "s3cret")
	r, err = http.DefaultClient.Do(req)
	if err != nil || r.StatusCode != http.StatusOK {
		t.Fatalf("with password: %v %v", r.Status, err)
	}
	if gotAuth != "" {
		t.Errorf("site saw Authorization %q", gotAuth)
	}

	// A phone link: ?forgesites_key= sets a cookie and drops the key.
	jar := &cookieJar{}
	c := &http.Client{Jar: jar}
	r, err = c.Get(front2.URL + "/about/?x=1&" + KeyParam + "=s3cret")
	if err != nil || r.StatusCode != http.StatusOK {
		t.Fatalf("key link: %v %v", r.Status, err)
	}
	if r.Request.URL.RequestURI() != "/about/?x=1" {
		t.Errorf("landed on %s", r.Request.URL.RequestURI())
	}
	r, _ = c.Get(front2.URL + "/next/")
	if r.StatusCode != http.StatusOK {
		t.Errorf("with the cookie: %s", r.Status)
	}
	if strings.Contains(gotCookie, "forgesites_share") {
		t.Errorf("site saw the share cookie: %q", gotCookie)
	}
	r, _ = http.Get(front2.URL + "/?" + KeyParam + "=wrong")
	if r.StatusCode != http.StatusUnauthorized {
		t.Errorf("wrong key: %s", r.Status)
	}
}

// cookieJar keeps cookies for any host (the test server is plain http, the
// share cookie is Secure, which net/http/cookiejar would not send back).
type cookieJar struct{ cs []*http.Cookie }

func (j *cookieJar) SetCookies(_ *url.URL, cs []*http.Cookie) { j.cs = append(j.cs, cs...) }
func (j *cookieJar) Cookies(*url.URL) []*http.Cookie          { return j.cs }

func TestReplacerDefaultPort(t *testing.T) {
	r := newReplacer("https://acme.test", "https://x.trycloudflare.com", "acme.test", "x.trycloudflare.com")
	in := `http://acme.test/a https://acme.test:443/b //acme.test/c https://sub.acme.test/d https://acme.test.example/e`
	want := `https://x.trycloudflare.com/a https://x.trycloudflare.com/b //x.trycloudflare.com/c https://sub.acme.test/d https://x.trycloudflare.com.example/e`
	if got := r.Replace(in); got != want {
		t.Errorf("\n got %s\nwant %s", got, want)
	}
}

func TestStartTunnel(t *testing.T) {
	dir := t.TempDir()
	bin := filepath.Join(dir, "cloudflared")
	script := "#!/bin/sh\necho 'INF Requesting new quick Tunnel on trycloudflare.com...' >&2\n" +
		"echo '|  https://quiet-river-ab12.trycloudflare.com  |' >&2\nexec sleep 30\n"
	if err := os.WriteFile(bin, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	tn, err := StartTunnel(bin, "127.0.0.1:1", filepath.Join(dir, "log"), 10*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	if tn.URL != "https://quiet-river-ab12.trycloudflare.com" {
		t.Errorf("URL = %q", tn.URL)
	}
	start := time.Now()
	tn.Stop()
	if time.Since(start) > 6*time.Second {
		t.Error("Stop took too long")
	}
	if b, _ := os.ReadFile(filepath.Join(dir, "log")); !strings.Contains(string(b), "quiet-river") {
		t.Errorf("log = %q", b)
	}

	// One that quits without an address.
	os.WriteFile(bin, []byte("#!/bin/sh\necho 'ERR failed to request quick Tunnel' >&2\nexit 1\n"), 0o755)
	if _, err := StartTunnel(bin, "127.0.0.1:1", filepath.Join(dir, "log"), 10*time.Second); err == nil || !strings.Contains(err.Error(), "failed to request") {
		t.Errorf("err = %v", err)
	}
}
