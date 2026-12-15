package daemon

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"path/filepath"
	"sort"
	"sync"
	"time"

	"forgesites/internal/api"
	"forgesites/internal/paths"
	"forgesites/internal/share"
)

// Sharing a site: a proxy on 127.0.0.1 (internal/share) plus a cloudflared
// quick tunnel to it. Shares live in memory only: they end when the daemon
// stops, at their time limit, or with Stop.

type activeShare struct {
	info   api.Share
	srv    *http.Server
	tunnel *share.Tunnel
	timer  *time.Timer
}

type shares struct {
	mu   sync.Mutex
	on   map[string]*activeShare
	busy map[string]bool
}

func (d *Daemon) handleShare(w http.ResponseWriter, r *http.Request) {
	var req api.ShareRequest
	if r.ContentLength > 0 {
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			reply(w, nil, badRequest(err))
			return
		}
	}
	s, err := d.StartShare(r.PathValue("name"), req)
	reply(w, s, err)
}

func (d *Daemon) handleUnshare(w http.ResponseWriter, r *http.Request) {
	d.StopShare(r.PathValue("name"))
	reply(w, map[string]bool{"ok": true}, nil)
}

// StartShare puts a site on the internet and returns its public address. A
// site already shared is shared again with the new settings.
func (d *Daemon) StartShare(name string, req api.ShareRequest) (api.Share, error) {
	if req.Hours < 0 || req.Hours > 24*7 {
		return api.Share{}, badRequest(errors.New("pick up to a week"))
	}
	var view *SiteView
	for _, v := range d.Views() {
		if v.Name == name {
			v := v
			view = &v
		}
	}
	if view == nil {
		return api.Share{}, notFound(fmt.Errorf("no site %q", name))
	}
	if d.Store.Get().WebOff {
		return api.Share{}, badRequest(errors.New("the web server is off; turn it on on Home first"))
	}
	if err := answers(view.URL); err != nil {
		return api.Share{}, badRequest(err)
	}

	d.share.mu.Lock()
	if d.share.busy[name] {
		d.share.mu.Unlock()
		return api.Share{}, httpError{http.StatusConflict, errors.New("this site is already being shared; wait a moment")}
	}
	if d.share.busy == nil {
		d.share.busy, d.share.on = map[string]bool{}, map[string]*activeShare{}
	}
	d.share.busy[name] = true
	d.share.mu.Unlock()
	defer func() {
		d.share.mu.Lock()
		delete(d.share.busy, name)
		d.share.mu.Unlock()
	}()
	d.StopShare(name)

	bin, ok := share.Find(d.Root)
	if !ok {
		d.Log.Printf("share: installing cloudflared")
		var err error
		if bin, err = share.Install(&http.Client{Timeout: 5 * time.Minute}, d.Root); err != nil {
			return api.Share{}, fmt.Errorf("couldn't install Cloudflare's tunnel: %w", err)
		}
	}
	proxy, err := share.NewProxy(view.URL, req.Password)
	if err != nil {
		return api.Share{}, err
	}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return api.Share{}, err
	}
	srv := &http.Server{Handler: proxy, ReadHeaderTimeout: 30 * time.Second}
	go func() { _ = srv.Serve(ln) }()
	logFile := filepath.Join(paths.Logs(d.Root), "share-"+name+".log")
	t, err := share.StartTunnel(bin, ln.Addr().String(), logFile, 60*time.Second)
	if err != nil {
		_ = srv.Close()
		return api.Share{}, err
	}
	a := &activeShare{srv: srv, tunnel: t,
		info: api.Share{Site: name, URL: t.URL, Password: req.Password, Started: time.Now()}}
	if req.Hours > 0 {
		a.info.Until = a.info.Started.Add(time.Duration(req.Hours) * time.Hour)
		a.timer = time.AfterFunc(time.Until(a.info.Until), func() { d.stopShare(name, a) })
	}
	d.share.mu.Lock()
	d.share.on[name] = a
	d.share.mu.Unlock()
	go func() {
		<-t.Done() // cloudflared quit by itself: the address is gone
		d.stopShare(name, a)
	}()
	d.Log.Printf("share: %s at %s", name, t.URL)
	return a.info, nil
}

// StopShare takes a site off the internet. Nothing happens if it isn't shared.
func (d *Daemon) StopShare(name string) {
	d.share.mu.Lock()
	a := d.share.on[name]
	d.share.mu.Unlock()
	if a != nil {
		d.stopShare(name, a)
	}
}

func (d *Daemon) stopShare(name string, a *activeShare) {
	d.share.mu.Lock()
	if d.share.on[name] == a {
		delete(d.share.on, name)
	}
	d.share.mu.Unlock()
	if a.timer != nil {
		a.timer.Stop()
	}
	a.tunnel.Stop()
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	_ = a.srv.Shutdown(ctx)
}

// Shares lists the shared sites by name.
func (d *Daemon) Shares() []api.Share {
	d.share.mu.Lock()
	defer d.share.mu.Unlock()
	var out []api.Share
	for _, a := range d.share.on {
		out = append(out, a.info)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Site < out[j].Site })
	return out
}

func (d *Daemon) stopAllShares() {
	for _, s := range d.Shares() {
		d.StopShare(s.Site)
	}
}

// answers checks that something listens where the site is served.
func answers(siteURL string) error {
	u, err := url.Parse(siteURL)
	if err != nil {
		return err
	}
	port := u.Port()
	if port == "" {
		port = map[string]string{"https": "443", "http": "80"}[u.Scheme]
	}
	c, err := net.DialTimeout("tcp", net.JoinHostPort("127.0.0.1", port), 2*time.Second)
	if err != nil {
		return fmt.Errorf("nothing answers for %s (port %s); turn on the web server on Home first", siteURL, port)
	}
	return c.Close()
}
