// Package daemon is sitemand: it keeps the web server and the PHP pools in
// line with config.json and the scan folders, and serves the local API the
// CLI and the Windows app use.
package daemon

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"siteman/internal/api"
	"slices"
	"strings"
	"sync"
	"time"

	"siteman/internal/config"
	"siteman/internal/dnsserver"
	"siteman/internal/mariadb"
	"siteman/internal/paths"
	"siteman/internal/php"
	"siteman/internal/project"
	"siteman/internal/supervisor"
	"siteman/internal/web"
)

// Daemon holds the running state.
type Daemon struct {
	Root  string
	Store *config.Store
	Sup   *supervisor.Supervisor
	Web   WebServer
	Log   *log.Logger

	mu       sync.Mutex
	views    []SiteView
	lastErr  string
	lastSync time.Time

	dbMu sync.Mutex
	dbs  map[string]*dbState // by MariaDB version
}

// dbState tracks one MariaDB version's server.
type dbState struct {
	busy        bool            // a database pass is running
	booted      bool            // root logins set up
	made        map[string]bool // databases known to exist
	err         string
	downloading bool
	dlFailed    time.Time // last failed download, retried after a while
}

// WebServer is the part of web.Server the daemon uses (tests swap it).
type WebServer interface {
	Apply(caddyfile string) error
	Stop() error
}

// New opens config.json under root.
func New(root string, logger *log.Logger) (*Daemon, error) {
	_, statErr := os.Stat(paths.Config(root))
	store, err := config.Open(paths.Config(root))
	if err != nil {
		return nil, err
	}
	if os.IsNotExist(statErr) {
		// First start: use the PHP the user already runs, not a fixed version.
		if v := php.SystemDefault(); v != "" {
			if err := store.Update(func(c *config.Config) error { c.DefaultPHP = v; return nil }); err != nil {
				return nil, err
			}
		}
	}
	return &Daemon{Root: root, Store: store, Sup: supervisor.New(), Web: &web.Server{}, Log: logger}, nil
}

// Sync brings PHP pools and the web server in line with the config and the
// folders on disk. It is safe to call often: unchanged state does nothing.
func (d *Daemon) Sync() error {
	d.mu.Lock()
	defer d.mu.Unlock()
	cfg := d.Store.Get()
	installed := php.Installed()
	views := Resolve(cfg, project.Scan(cfg.ScanFolders), installed)

	var errs []string
	want := map[string]bool{}
	for _, v := range PHPVersionsInUse(views, installed) {
		spec, err := php.Prepare(d.Root, v, php.Options{})
		if err != nil {
			errs = append(errs, err.Error())
			continue
		}
		want[spec.Name] = true
		d.Sup.Ensure(spec)
	}
	for _, name := range d.Sup.Names() {
		if strings.HasPrefix(name, "php") && !want[name] {
			d.Sup.Stop(name) // no site uses that version any more
		}
	}

	wantDB := map[string]bool{}
	for _, version := range MariaDBVersionsInUse(cfg, views) {
		port := mariadb.Port(version, cfg.MariaDB, cfg.Ports.MariaDB)
		if port == 0 {
			errs = append(errs, "unsupported MariaDB version "+version)
			continue
		}
		if _, err := mariadb.Find(d.Root, version); err != nil {
			d.downloadMariaDB(version)
			continue
		}
		spec, err := mariadb.Prepare(d.Root, version, port)
		if err != nil {
			errs = append(errs, err.Error())
			d.dbMu.Lock()
			d.state(version).err = firstLines(err.Error(), 2)
			d.dbMu.Unlock()
			continue
		}
		wantDB[spec.Name] = true
		d.Sup.Ensure(spec)
		d.ensureDatabases(version, views)
	}
	for _, name := range d.Sup.Names() {
		if strings.HasPrefix(name, "mariadb") && !wantDB[name] {
			d.Sup.Stop(name)
		}
	}

	cf := web.Caddyfile(web.Options{
		HTTPPort: cfg.Ports.HTTP, HTTPSPort: cfg.Ports.HTTPS,
		Storage: paths.Caddy(d.Root), LogDir: paths.Logs(d.Root),
		MailUI: 0, TLD: cfg.TLD,
	}, WebSites(d.Root, views, installed))
	if err := os.WriteFile(filepath.Join(d.Root, "Caddyfile"), []byte(cf), 0o600); err != nil {
		errs = append(errs, err.Error())
	}
	if err := d.Web.Apply(cf); err != nil {
		errs = append(errs, err.Error())
	}

	// Tell each site about its database server's state.
	d.dbMu.Lock()
	for i, v := range views {
		st := d.state(v.MariaDB.Version)
		switch {
		case st.downloading:
			views[i].Problems = append(views[i].Problems, "MariaDB "+v.MariaDB.Version+" is downloading")
		case st.err != "":
			views[i].Problems = append(views[i].Problems, "MariaDB "+v.MariaDB.Version+": "+st.err)
		}
	}
	d.dbMu.Unlock()

	d.views, d.lastSync = views, time.Now()
	d.lastErr = strings.Join(errs, "; ")
	if d.lastErr != "" {
		return errors.New(d.lastErr)
	}
	return nil
}

// state returns a version's tracking state; call with dbMu held.
func (d *Daemon) state(version string) *dbState {
	if d.dbs == nil {
		d.dbs = map[string]*dbState{}
	}
	st := d.dbs[version]
	if st == nil {
		st = &dbState{made: map[string]bool{}}
		d.dbs[version] = st
	}
	return st
}

// downloadMariaDB fetches a missing version from mariadb.org in the
// background; the next sync starts it. A failure is retried after 10 minutes.
func (d *Daemon) downloadMariaDB(version string) {
	d.dbMu.Lock()
	st := d.state(version)
	if st.downloading || time.Since(st.dlFailed) < 10*time.Minute {
		d.dbMu.Unlock()
		return
	}
	st.downloading, st.err = true, ""
	d.dbMu.Unlock()
	go func() {
		d.Log.Printf("downloading MariaDB %s", version)
		err := mariadb.Install(&http.Client{Timeout: 30 * time.Minute}, d.Root, version, nil)
		d.dbMu.Lock()
		st.downloading = false
		if err != nil {
			st.err, st.dlFailed = "download failed: "+err.Error(), time.Now()
			d.Log.Printf("MariaDB %s: %v", version, err)
		}
		d.dbMu.Unlock()
		if err == nil {
			d.Log.Printf("MariaDB %s downloaded", version)
			_ = d.Sync()
		}
	}()
}

// ensureDatabases waits for a version's server in the background, then
// creates the missing databases of the sites that use it. One pass per
// version runs at a time; the next sync picks up whatever it missed.
func (d *Daemon) ensureDatabases(version string, views []SiteView) {
	d.dbMu.Lock()
	st := d.state(version)
	if st.busy {
		d.dbMu.Unlock()
		return
	}
	var missing []string
	for _, v := range views {
		if v.MariaDB.Version == version && v.DB != "" && !st.made[v.DB] {
			missing = append(missing, v.DB)
		}
	}
	if len(missing) == 0 && st.booted {
		d.dbMu.Unlock()
		return
	}
	st.busy = true
	d.dbMu.Unlock()

	go func() {
		err := d.databasePass(version, st, missing)
		d.dbMu.Lock()
		defer d.dbMu.Unlock()
		st.busy, st.err = false, ""
		if err != nil {
			st.err = err.Error()
			d.Log.Printf("MariaDB %s: %v", version, err)
		}
	}()
}

func (d *Daemon) databasePass(version string, st *dbState, missing []string) error {
	r, err := mariadb.Find(d.Root, version)
	if err != nil {
		return err
	}
	c := mariadb.NewClient(d.Root, r)
	if err := c.WaitReady(60 * time.Second); err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	d.dbMu.Lock()
	booted := st.booted
	d.dbMu.Unlock()
	if !booted {
		if err := c.Bootstrap(ctx); err != nil {
			return err
		}
		d.dbMu.Lock()
		st.booted = true
		d.dbMu.Unlock()
	}
	for _, db := range missing {
		if err := c.EnsureDatabase(ctx, db); err != nil {
			return err
		}
		d.dbMu.Lock()
		st.made[db] = true
		d.dbMu.Unlock()
		d.Log.Printf("database %s ready on MariaDB %s", db, version)
	}
	return nil
}

// Views returns the sites from the last sync.
func (d *Daemon) Views() []SiteView {
	d.mu.Lock()
	defer d.mu.Unlock()
	return append([]SiteView(nil), d.views...)
}

// Status for `siteman status` and the app.
type Status = api.Status

// DBStatus is the database server's state.
type DBStatus = api.DBStatus

// Status reports the daemon's state.
func (d *Daemon) Status() Status {
	d.mu.Lock()
	defer d.mu.Unlock()
	cfg := d.Store.Get()
	var dbs []DBStatus
	d.dbMu.Lock()
	for _, version := range MariaDBVersionsInUse(cfg, d.views) {
		st := d.state(version)
		dbs = append(dbs, DBStatus{Version: version, Port: mariadb.Port(version, cfg.MariaDB, cfg.Ports.MariaDB),
			Default: version == cfg.MariaDB, Ready: st.booted && st.err == "", Downloading: st.downloading, Error: st.err})
	}
	d.dbMu.Unlock()
	set := api.Settings{DefaultPHP: cfg.DefaultPHP, MariaDB: cfg.MariaDB, ScanFolders: cfg.ScanFolders,
		TLD: cfg.TLD, HTTPPort: cfg.Ports.HTTP, HTTPSPort: cfg.Ports.HTTPS, DNSPort: cfg.Ports.DNS}
	inst := mariadb.Installed(d.Root)
	if sys, err := mariadb.FindSystem(); err == nil && !slices.Contains(inst, sys.Version) {
		inst = append(inst, sys.Version)
	}
	return Status{Version: api.Version, Settings: set, MariaDBInstalled: inst, Root: d.Root, LastSync: d.lastSync, LastErr: d.lastErr,
		PHP: php.Installed(), Procs: d.Sup.States(), Sites: len(d.views), MariaDB: dbs}
}

// Run syncs, serves the API, re-syncs every interval (to pick up new folders)
// and stops everything when ctx ends.
func (d *Daemon) Run(ctx context.Context, interval time.Duration) error {
	for _, dir := range []string{d.Root, paths.Run(d.Root), paths.Logs(d.Root)} {
		if _, err := paths.Ensure(dir); err != nil {
			return err
		}
	}
	token, err := EnsureToken(d.Root)
	if err != nil {
		return err
	}
	if err := d.Sync(); err != nil {
		d.Log.Printf("sync: %v", err)
	}
	cfg := d.Store.Get()
	dnsSrv := dnsserver.New(cfg.TLD)
	if err := dnsSrv.Start(fmt.Sprintf("127.0.0.1:%d", cfg.Ports.DNS)); err != nil {
		d.Log.Printf("dns: %v (.%s names will not resolve on this machine)", err, cfg.TLD)
	} else {
		defer dnsSrv.Stop()
	}
	stopAPI, err := d.serveAPI(fmt.Sprintf("127.0.0.1:%d", cfg.Ports.API), token)
	if err != nil {
		return err
	}
	defer stopAPI()

	t := time.NewTicker(interval)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			d.Log.Printf("stopping")
			d.Sup.StopAll()
			_ = d.Web.Stop()
			return nil
		case <-t.C:
			if err := d.Sync(); err != nil {
				d.Log.Printf("sync: %v", err)
			}
		}
	}
}

// TokenFile holds the API token the clients send.
func TokenFile(root string) string { return paths.Token(root) }

// EnsureToken returns the API token, creating it the first time.
func EnsureToken(root string) (string, error) {
	if data, err := os.ReadFile(TokenFile(root)); err == nil && len(strings.TrimSpace(string(data))) >= 32 {
		return strings.TrimSpace(string(data)), nil
	}
	buf := make([]byte, 32)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	token := hex.EncodeToString(buf)
	if err := os.WriteFile(TokenFile(root), []byte(token+"\n"), 0o600); err != nil {
		return "", err
	}
	return token, nil
}

// firstLines keeps the start of a long error for status and site problems.
func firstLines(s string, n int) string {
	lines := strings.Split(strings.TrimSpace(s), "\n")
	if len(lines) > n {
		lines = lines[:n]
	}
	return strings.Join(lines, " ")
}
