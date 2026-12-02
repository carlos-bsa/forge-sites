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
	"os"
	"path/filepath"
	"siteman/internal/api"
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

	dbMu      sync.Mutex
	dbBusy    bool            // a database pass is running
	dbVersion string          // version the bootstrap ran for
	dbMade    map[string]bool // databases known to exist
	dbErr     string
}

// WebServer is the part of web.Server the daemon uses (tests swap it).
type WebServer interface {
	Apply(caddyfile string) error
	Stop() error
}

// New opens config.json under root.
func New(root string, logger *log.Logger) (*Daemon, error) {
	store, err := config.Open(paths.Config(root))
	if err != nil {
		return nil, err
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

	if len(views) > 0 {
		spec, err := mariadb.Prepare(d.Root, cfg.MariaDB, cfg.Ports.MariaDB)
		if err != nil {
			errs = append(errs, err.Error())
			d.Sup.Stop("mariadb")
		} else {
			d.Sup.Ensure(spec)
			d.ensureDatabases(cfg.MariaDB, views)
		}
	} else {
		d.Sup.Stop("mariadb")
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

	d.views, d.lastSync = views, time.Now()
	d.lastErr = strings.Join(errs, "; ")
	if d.lastErr != "" {
		return errors.New(d.lastErr)
	}
	return nil
}

// ensureDatabases waits for MariaDB in the background, then creates any
// site database that is missing. One pass runs at a time; the next sync
// picks up whatever this one missed.
func (d *Daemon) ensureDatabases(version string, views []SiteView) {
	d.dbMu.Lock()
	if d.dbBusy {
		d.dbMu.Unlock()
		return
	}
	if d.dbVersion != version {
		d.dbMade, d.dbVersion = map[string]bool{}, ""
	}
	var missing []string
	for _, v := range views {
		if v.DB != "" && !d.dbMade[v.DB] {
			missing = append(missing, v.DB)
		}
	}
	if len(missing) == 0 && d.dbVersion == version {
		d.dbMu.Unlock()
		return
	}
	d.dbBusy = true
	d.dbMu.Unlock()

	go func() {
		err := d.databasePass(version, missing)
		d.dbMu.Lock()
		defer d.dbMu.Unlock()
		d.dbBusy = false
		d.dbErr = ""
		if err != nil {
			d.dbErr = err.Error()
			d.Log.Printf("mariadb: %v", err)
		}
	}()
}

func (d *Daemon) databasePass(version string, missing []string) error {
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
	needBoot := d.dbVersion != version
	d.dbMu.Unlock()
	if needBoot {
		if err := c.Bootstrap(ctx); err != nil {
			return err
		}
		d.dbMu.Lock()
		d.dbVersion = version
		d.dbMu.Unlock()
	}
	for _, db := range missing {
		if err := c.EnsureDatabase(ctx, db); err != nil {
			return err
		}
		d.dbMu.Lock()
		d.dbMade[db] = true
		d.dbMu.Unlock()
		d.Log.Printf("database %s ready", db)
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
	d.dbMu.Lock()
	db := DBStatus{Version: cfg.MariaDB, Port: cfg.Ports.MariaDB, Ready: d.dbVersion == cfg.MariaDB, Error: d.dbErr}
	d.dbMu.Unlock()
	return Status{Root: d.Root, LastSync: d.lastSync, LastErr: d.lastErr,
		PHP: php.Installed(), Procs: d.Sup.States(), Sites: len(d.views), MariaDB: db}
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
