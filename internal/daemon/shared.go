package daemon

import (
	"crypto/rand"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"forgesites/internal/multisite"
	"forgesites/internal/pantheon"
	"forgesites/internal/paths"
	"slices"
	"strings"

	"forgesites/internal/api"
	"forgesites/internal/config"
	"forgesites/internal/mariadb"
	"forgesites/internal/project"
	"forgesites/internal/siteenv"
	"forgesites/internal/wpconfig"
)

// sharedMariaDB settles the one MariaDB every site uses: Ubuntu's own
// server when it is installed (unless a ForgeSites version was picked), else
// the version ForgeSites downloaded. It records the choice in config.json and
// returns "system", "forgesites" or "" when there is none yet.
func (d *Daemon) sharedMariaDB(cfg *config.Config) string {
	source, version := "", cfg.MariaDB
	installed := mariadb.Installed(d.Root)
	sys, sysErr := mariadb.FindSystem()
	switch {
	case cfg.MariaDBSource != "forgesites" && sysErr == nil:
		source, version = "system", sys.Version
	case slices.Contains(installed, version):
		source = "forgesites"
	case len(installed) > 0:
		source, version = "forgesites", installed[len(installed)-1]
	default:
		version = ""
	}
	if version != cfg.MariaDB {
		if err := d.Store.Update(func(c *config.Config) error { c.MariaDB = version; return nil }); err != nil {
			d.Log.Printf("config: %v", err)
		}
		cfg.MariaDB = version
	}
	d.dbMu.Lock()
	d.dbSource = source
	d.dbMu.Unlock()
	return source
}

// sendmail is PHP's sendmail_path: this binary handing mail to Mailpit.
func (d *Daemon) sendmail(cfg config.Config) string {
	bin, err := os.Executable()
	if err != nil {
		return ""
	}
	if p, err := filepath.EvalSymlinks(bin); err == nil {
		bin = p
	}
	return fmt.Sprintf("%s sendmail --smtp 127.0.0.1:%d -t -i", bin, cfg.Ports.SMTP)
}

// localConfig writes a WordPress site's wp-config-local.php (or whatever
// its wp-config.php loads) and records the result on the view.
func (d *Daemon) localConfig(v *SiteView, cfg config.Config, login mariadb.Login, replace bool) error {
	if v.Kind != project.WordPress || v.MariaDB.Version == "" {
		return nil
	}
	info := project.Inspect(v.Path)
	dir, ok := wpconfig.Find(v.Path, info.Docroot)
	if !ok {
		v.WPConfig = &WPConfig{State: string(wpconfig.NoConfig), Note: "no wp-config.php yet"}
		return nil
	}
	secret, err := d.secret()
	if err != nil {
		return err
	}
	vals := wpconfig.Values{
		DBName: v.DB, DBUser: login.User, DBPassword: login.Password, DBHost: v.DBHost,
		URL: v.URL, SMTPPort: cfg.Ports.SMTP, Secret: secret,
		Debug: v.Debug, DebugLog: paths.SiteErrorLog(d.Root, v.Name),
		Multisite: v.Multisite,
	}
	if sv := v.Services; sv != nil {
		if sv.RedisPrefix != "" {
			vals.RedisPort, vals.RedisDB, vals.RedisPrefix = cfg.Ports.Redis, sv.RedisDB, sv.RedisPrefix
		}
	}
	res, err := wpconfig.Ensure(dir, vals, replace)
	if err != nil {
		v.Problems = append(v.Problems, "local config: "+err.Error())
		return err
	}
	v.WPConfig = &WPConfig{State: string(res.State), File: res.File, Note: res.Note}
	if res.State == wpconfig.Theirs && !v.PantheonEnv && !siteenv.UsesForgeSites(res.File) {
		v.Problems = append(v.Problems, res.Note+": its database settings may not match ForgeSites'")
	}
	return nil
}

// WPConfig is a site's local config state.
type WPConfig = api.WPConfig

// secret is the per-install key the sites' WordPress keys derive from.
func (d *Daemon) secret() ([]byte, error) {
	p := filepath.Join(d.Root, "wp-secret")
	if b, err := os.ReadFile(p); err == nil && len(b) >= 32 {
		return b, nil
	}
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return nil, err
	}
	return b, os.WriteFile(p, b, 0o600)
}

// handleLocalConfig writes one site's local config now; with replace it
// takes over a local file ForgeSites didn't write (keeping a copy).
func (d *Daemon) handleLocalConfig(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Replace bool `json:"replace"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		reply(w, nil, badRequest(err))
		return
	}
	name := r.PathValue("name")
	login, err := mariadb.EnsureLogin(d.Root)
	if err != nil {
		reply(w, nil, err)
		return
	}
	for _, v := range d.Views() {
		if v.Name == name {
			err := d.localConfig(&v, d.Store.Get(), login, req.Replace)
			if err == nil {
				err = d.Sync()
			}
			reply(w, v.WPConfig, err)
			return
		}
	}
	reply(w, nil, notFound(fmt.Errorf("no site called %s", name)))
}

// handleSiteMariaDB moves one site to another MariaDB version ("" = back to
// the shared one).
func (d *Daemon) handleSiteMariaDB(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Version string `json:"version"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		reply(w, nil, badRequest(err))
		return
	}
	if req.Version != "" && mariadb.Port(req.Version, "", 0) == 0 {
		reply(w, nil, badRequest(fmt.Errorf("invalid MariaDB version %q", req.Version)))
		return
	}
	if req.Version == d.Store.Get().MariaDB {
		req.Version = ""
	}
	reply(w, nil, d.updateSite(r.PathValue("name"), func(s *config.Site) { s.MariaDB = req.Version }))
}

// handleSitePantheon links a site to a Pantheon site ("" unlinks).
func (d *Daemon) handleSitePantheon(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Site string `json:"site"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		reply(w, nil, badRequest(err))
		return
	}
	if req.Site != "" && !pantheon.ValidName(req.Site) {
		reply(w, nil, badRequest(fmt.Errorf("invalid Pantheon site %q", req.Site)))
		return
	}
	pantheon.LinkedWithActive(d.Root, req.Site)
	reply(w, nil, d.updateSite(r.PathValue("name"), func(s *config.Site) { s.Pantheon = req.Site }))
}

// siteMultisite reads what a WordPress site's wp-config.php says about
// multisite.
func siteMultisite(v SiteView) multisite.Config {
	info := project.Inspect(v.Path)
	dir, ok := wpconfig.Find(v.Path, info.Docroot)
	if !ok {
		return multisite.Config{}
	}
	return multisite.Read(dir)
}

// urlHost is a URL's host, without scheme or port.
func urlHost(u string) string {
	u = strings.TrimPrefix(strings.TrimPrefix(u, "https://"), "http://")
	u, _, _ = strings.Cut(u, "/")
	host, _, _ := strings.Cut(u, ":")
	return host
}
