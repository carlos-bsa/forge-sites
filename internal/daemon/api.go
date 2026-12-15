package daemon

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"forgesites/internal/api"
	"strings"
	"time"

	"forgesites/internal/config"
	"forgesites/internal/mariadb"
	"forgesites/internal/pantheon"
	"forgesites/internal/paths"
	"forgesites/internal/php"
)

// The API listens on 127.0.0.1 only. WSL forwards localhost to Windows, so the
// Windows app reaches it too. Every request needs the token from api-token.

func (d *Daemon) serveAPI(addr, token string) (func(), error) {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /v1/status", func(w http.ResponseWriter, r *http.Request) { reply(w, d.Status(), nil) })
	mux.HandleFunc("GET /v1/sites", func(w http.ResponseWriter, r *http.Request) {
		views := d.Views()
		d.fillGit(views)
		for i := range views {
			views[i].RecentErrors = recentErrors(paths.SiteErrorLog(d.Root, views[i].Name), time.Now())
			if p := pantheon.LastPull(d.Root, views[i].Name); p != nil {
				views[i].LastPull = &api.Pull{Site: p.Site, Env: p.Env, Time: p.Time, DB: p.DB, Files: p.Files}
			}
		}
		reply(w, views, nil)
	})
	mux.HandleFunc("POST /v1/sync", func(w http.ResponseWriter, r *http.Request) { reply(w, d.Status(), d.Sync()) })
	mux.HandleFunc("POST /v1/sites", d.handleAdd)
	mux.HandleFunc("DELETE /v1/sites/{name}", d.handleRemove)
	mux.HandleFunc("POST /v1/sites/{name}/php", d.handlePHP)
	mux.HandleFunc("POST /v1/sites/{name}/secure", d.handleSecure)
	mux.HandleFunc("POST /v1/sites/{name}/mariadb", d.handleSiteMariaDB)
	mux.HandleFunc("POST /v1/sites/{name}/wpconfig", d.handleLocalConfig)
	mux.HandleFunc("POST /v1/sites/{name}/pantheon", d.handleSitePantheon)
	mux.HandleFunc("POST /v1/sites/{name}/debug", d.handleDebug)
	mux.HandleFunc("POST /v1/sites/{name}/pantheon-env", d.handlePantheonEnv)
	mux.HandleFunc("POST /v1/sites/{name}/pantheon/sync", d.handleSync)
	mux.HandleFunc("POST /v1/sites/{name}/wpengine", d.handleWPELink)
	mux.HandleFunc("DELETE /v1/sites/{name}/wpengine/{install}", d.handleWPEUnlink)
	mux.HandleFunc("POST /v1/sites/{name}/wpengine/pull", d.handleWPEPull)
	mux.HandleFunc("POST /v1/sites/{name}/media", d.handleMedia)
	mux.HandleFunc("GET /v1/jobs/{id}", d.handleJob)
	mux.HandleFunc("POST /v1/sites/{name}/git/branch", d.handleNewBranch)
	mux.HandleFunc("POST /v1/sites/{name}/git/switch", d.handleSwitchBranch)
	mux.HandleFunc("POST /v1/sites/{name}/git/fetch", d.handleFetch)
	mux.HandleFunc("GET /v1/sites/{name}/git/branches", d.handleBranches)
	mux.HandleFunc("GET /v1/sites/{name}/lando", d.handleSiteLando)
	mux.HandleFunc("POST /v1/sites/{name}/import", d.handleImport)
	mux.HandleFunc("GET /v1/mariadb/databases", d.handleDatabases)
	mux.HandleFunc("POST /v1/lando/poweroff", d.handlePowerOff)
	mux.HandleFunc("POST /v1/sites/{name}/share", d.handleShare)
	mux.HandleFunc("DELETE /v1/sites/{name}/share", d.handleUnshare)
	mux.HandleFunc("GET /v1/sites/{name}/logs", d.handleLogs)
	mux.HandleFunc("POST /v1/sites/{name}/logs/clear", d.handleClearLog)
	mux.HandleFunc("POST /v1/mariadb", d.handleMariaDB)
	mux.HandleFunc("POST /v1/mariadb/power", d.handleMariaDBPower)
	mux.HandleFunc("POST /v1/mariadb/password", d.handleDBPassword)
	mux.HandleFunc("POST /v1/parts", d.handleParts)
	mux.HandleFunc("POST /v1/search/version", d.handleSearchVersion)
	mux.HandleFunc("DELETE /v1/leftovers/{name}", d.handleDeleteLeftover)
	mux.HandleFunc("POST /v1/sites/{name}/redis/flush", d.handleRedisFlush)
	mux.HandleFunc("POST /v1/php/{version}/reload", d.handlePHPReload)
	mux.HandleFunc("POST /v1/settings", d.handleSettings)
	mux.HandleFunc("GET /v1/ca", d.handleCA)

	ln, err := net.Listen("tcp", addr)
	if err != nil {
		return nil, fmt.Errorf("API on %s: %w", addr, err)
	}
	srv := &http.Server{Handler: auth(token, mux), ReadHeaderTimeout: 10 * time.Second}
	go func() { _ = srv.Serve(ln) }()
	return func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = srv.Shutdown(ctx)
	}, nil
}

func auth(token string, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
		if subtle.ConstantTimeCompare([]byte(got), []byte(token)) != 1 {
			http.Error(w, `{"error":"unauthorized"}`, http.StatusUnauthorized)
			return
		}
		next.ServeHTTP(w, r)
	})
}

// AddRequest is the body of POST /v1/sites.
type AddRequest = api.AddRequest

func (d *Daemon) handleAdd(w http.ResponseWriter, r *http.Request) {
	var req AddRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		reply(w, nil, badRequest(err))
		return
	}
	reply(w, nil, d.Add(req))
}

// Add records a site and syncs.
func (d *Daemon) Add(req AddRequest) error {
	if !filepath.IsAbs(req.Path) {
		return badRequest(fmt.Errorf("path must be absolute: %s", req.Path))
	}
	if st, err := os.Stat(req.Path); err != nil || !st.IsDir() {
		return badRequest(fmt.Errorf("%s is not a folder", req.Path))
	}
	name := req.Name
	if name == "" {
		name = config.Slug(filepath.Base(req.Path))
	}
	if req.PHP != "" && !php.ValidVersion(req.PHP) {
		return badRequest(fmt.Errorf("invalid PHP version %q", req.PHP))
	}
	err := d.Store.Update(func(c *config.Config) error {
		for _, s := range c.Sites {
			if s.Name == name {
				return badRequest(fmt.Errorf("a site called %s already exists", name))
			}
		}
		c.Sites = append(c.Sites, config.Site{Name: name, Path: filepath.Clean(req.Path),
			PHP: req.PHP, Secure: req.Secure, Domains: req.Extra})
		return nil
	})
	if err != nil {
		return err
	}
	return d.Sync()
}

func (d *Daemon) handleRemove(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	err := d.Store.Update(func(c *config.Config) error {
		for i, s := range c.Sites {
			if s.Name == name {
				c.Sites = append(c.Sites[:i], c.Sites[i+1:]...)
				return nil
			}
		}
		return notFound(fmt.Errorf("no recorded site called %s (sites found in a scan folder go away when their folder does)", name))
	})
	if err == nil {
		d.StopShare(name)
		err = d.Sync()
	}
	reply(w, nil, err)
}

func (d *Daemon) handlePHP(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Version string `json:"version"` // "" = follow the project again
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		reply(w, nil, badRequest(err))
		return
	}
	if req.Version != "" && !php.ValidVersion(req.Version) {
		reply(w, nil, badRequest(fmt.Errorf("invalid PHP version %q", req.Version)))
		return
	}
	reply(w, nil, d.updateSite(r.PathValue("name"), func(s *config.Site) { s.PHP = req.Version }))
}

func (d *Daemon) handleSecure(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Secure bool `json:"secure"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		reply(w, nil, badRequest(err))
		return
	}
	reply(w, nil, d.updateSite(r.PathValue("name"), func(s *config.Site) { s.Secure = req.Secure }))
}

// handleCA serves the local CA's root certificate (PEM) so the Windows
// helper can trust it. It exists once Caddy has issued a first certificate.
func (d *Daemon) handleCA(w http.ResponseWriter, r *http.Request) {
	data, err := os.ReadFile(CARoot(d.Root))
	if err != nil {
		reply(w, nil, notFound(errors.New("no local CA yet; it is created with the first secure site")))
		return
	}
	w.Header().Set("Content-Type", "application/x-pem-file")
	w.Write(data)
}

// CARoot is the root certificate of Caddy's local CA.
func CARoot(root string) string {
	return filepath.Join(paths.Caddy(root), "pki", "authorities", "local", "root.crt")
}

func (d *Daemon) handleSettings(w http.ResponseWriter, r *http.Request) {
	var req api.Settings
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		reply(w, nil, badRequest(err))
		return
	}
	if req.DefaultPHP != "" && !php.ValidVersion(req.DefaultPHP) {
		reply(w, nil, badRequest(fmt.Errorf("invalid PHP version %q", req.DefaultPHP)))
		return
	}
	if req.MariaDB != "" && !php.ValidVersion(req.MariaDB) {
		reply(w, nil, badRequest(fmt.Errorf("invalid MariaDB version %q", req.MariaDB)))
		return
	}
	for _, f := range req.ScanFolders {
		if !filepath.IsAbs(f) {
			reply(w, nil, badRequest(fmt.Errorf("project folder %q must be a full WSL path", f)))
			return
		}
	}
	cur := d.Store.Get().Ports
	for _, p := range []int{req.HTTPPort, req.HTTPSPort} {
		if p != 0 && (p < 1 || p > 65535) {
			reply(w, nil, badRequest(fmt.Errorf("port %d is out of range", p)))
			return
		}
		if p != 0 && (p == cur.DNS || p == cur.API || p == cur.MariaDB || p == cur.SMTP || p == cur.MailUI) {
			reply(w, nil, badRequest(fmt.Errorf("port %d is already used by another part of ForgeSites", p)))
			return
		}
	}
	httpP, httpsP := cur.HTTP, cur.HTTPS
	if req.HTTPPort != 0 {
		httpP = req.HTTPPort
	}
	if req.HTTPSPort != 0 {
		httpsP = req.HTTPSPort
	}
	if httpP == httpsP {
		reply(w, nil, badRequest(fmt.Errorf("HTTP and HTTPS need different ports")))
		return
	}
	for _, p := range []int{req.HTTPPort, req.HTTPSPort} {
		if p != 0 && p != cur.HTTP && p != cur.HTTPS && portBusy(p) {
			reply(w, nil, badRequest(fmt.Errorf("port %d is in use by another program in WSL", p)))
			return
		}
	}
	err := d.Store.Update(func(c *config.Config) error {
		c.Ports.HTTP, c.Ports.HTTPS = httpP, httpsP
		if req.DefaultPHP != "" {
			c.DefaultPHP = req.DefaultPHP
		}
		if req.MariaDB != "" {
			c.MariaDB = req.MariaDB
		}
		if req.ScanFolders != nil {
			c.ScanFolders = req.ScanFolders
		}
		return nil
	})
	if err == nil {
		err = d.Sync()
	}
	reply(w, d.Status(), err)
}

func (d *Daemon) handleMariaDB(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Version string `json:"version"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		reply(w, nil, badRequest(err))
		return
	}
	if !php.ValidVersion(req.Version) {
		reply(w, nil, badRequest(fmt.Errorf("invalid MariaDB version %q", req.Version)))
		return
	}
	source := "forgesites"
	if sys, err := mariadb.FindSystem(); err == nil && sys.Version == req.Version {
		source = "system"
	} else if _, err := mariadb.Find(d.Root, req.Version); err != nil {
		reply(w, nil, badRequest(err))
		return
	}
	err := d.Store.Update(func(c *config.Config) error {
		c.MariaDB, c.MariaDBSource = req.Version, source
		return nil
	})
	if err == nil {
		err = d.Sync()
	}
	reply(w, nil, err)
}

// updateSite changes a site, recording a scanned site in config.json first.
func (d *Daemon) updateSite(name string, fn func(*config.Site)) error {
	var view *SiteView
	for _, v := range d.Views() {
		if v.Name == name {
			v := v
			view = &v
		}
	}
	if view == nil {
		return notFound(fmt.Errorf("no site called %s", name))
	}
	err := d.Store.Update(func(c *config.Config) error {
		for i := range c.Sites {
			if c.Sites[i].Name == name {
				fn(&c.Sites[i])
				return nil
			}
		}
		s := config.Site{Name: name, Path: view.Path}
		fn(&s)
		c.Sites = append(c.Sites, s)
		return nil
	})
	if err != nil {
		return err
	}
	return d.Sync()
}

type httpError struct {
	code int
	err  error
}

func (e httpError) Error() string { return e.err.Error() }

func badRequest(err error) error { return httpError{http.StatusBadRequest, err} }
func notFound(err error) error   { return httpError{http.StatusNotFound, err} }

func reply(w http.ResponseWriter, body any, err error) {
	w.Header().Set("Content-Type", "application/json")
	if err != nil {
		code := http.StatusInternalServerError
		var he httpError
		if errors.As(err, &he) {
			code = he.code
		}
		w.WriteHeader(code)
		_ = json.NewEncoder(w).Encode(map[string]string{"error": err.Error()})
		return
	}
	if body == nil {
		body = map[string]bool{"ok": true}
	}
	_ = json.NewEncoder(w).Encode(body)
}

// handlePHPReload restarts a version's PHP-FPM, so new extensions load.
func (d *Daemon) handlePHPReload(w http.ResponseWriter, r *http.Request) {
	v := r.PathValue("version")
	if !php.ValidVersion(v) {
		reply(w, nil, badRequest(fmt.Errorf("invalid PHP version %q", v)))
		return
	}
	d.Sup.Stop("php" + v)
	reply(w, nil, d.Sync())
}

// handleMariaDBPower stops or starts the MariaDB servers ForgeSites runs. The
// system server (Ubuntu's) is switched by systemd as root, which the app
// and `forgesites db stop|start` do before calling this.
func (d *Daemon) handleMariaDBPower(w http.ResponseWriter, r *http.Request) {
	var req struct {
		On bool `json:"on"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		reply(w, nil, badRequest(err))
		return
	}
	err := d.Store.Update(func(c *config.Config) error { c.MariaDBOff = !req.On; return nil })
	if err == nil {
		err = d.Sync()
	}
	reply(w, nil, err)
}

// handleParts switches ForgeSites' parts on and off: {"web": false, "php": true}.
// The choice is kept in config.json, so it lasts across restarts.
func (d *Daemon) handleParts(w http.ResponseWriter, r *http.Request) {
	var req map[string]bool
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		reply(w, nil, badRequest(err))
		return
	}
	err := d.Store.Update(func(c *config.Config) error {
		for name, on := range req {
			if err := c.SetPart(name, on); err != nil {
				return badRequest(err)
			}
		}
		return nil
	})
	if err == nil {
		err = d.Sync()
	}
	reply(w, d.Status(), err)
}

// handlePantheonEnv switches a site's Pantheon-style environment variables.
func (d *Daemon) handlePantheonEnv(w http.ResponseWriter, r *http.Request) {
	var req struct {
		On bool `json:"on"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		reply(w, nil, badRequest(err))
		return
	}
	if err := d.updateSite(r.PathValue("name"), func(s *config.Site) { s.PantheonEnv = req.On }); err != nil {
		reply(w, nil, err)
		return
	}
	reply(w, nil, d.Sync())
}
