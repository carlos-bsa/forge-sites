// Package daemon is forgesitesd: it keeps the web server and the PHP pools in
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
	"forgesites/internal/adminer"
	"forgesites/internal/api"
	"forgesites/internal/gitstat"
	"forgesites/internal/jobs"
	"slices"
	"strings"
	"sync"
	"time"

	"forgesites/internal/config"
	"forgesites/internal/dnsserver"
	"forgesites/internal/mailpit"
	"forgesites/internal/mariadb"
	"forgesites/internal/paths"
	"forgesites/internal/php"
	"forgesites/internal/project"
	"forgesites/internal/siteenv"
	"forgesites/internal/supervisor"
	"forgesites/internal/web"
)

// Daemon holds the running state.
type Daemon struct {
	Root  string
	Store *config.Store
	Sup   *supervisor.Supervisor
	Web   WebServer
	Log   *log.Logger
	Jobs  *jobs.Manager // Pantheon pulls and pushes; nil until Run opens it

	git gitstat.Cache // each site folder's git state, read every few seconds

	landoMu   sync.Mutex
	lando     []string  // running Lando apps, refreshed in the background
	landoAt   time.Time // when lando was last asked for
	landoBusy bool

	mu       sync.Mutex
	views    []SiteView
	lastErr  string
	lastSync time.Time

	dns   *dnsserver.Server // nil while .test DNS is off
	webOn bool              // Caddy is loaded

	share shares // sites shared on the internet

	clean cleaner // removes what gone sites leave behind

	dbMu     sync.Mutex
	dbs      map[string]*dbState // by MariaDB version
	dbSource string              // "system", "forgesites" or "" (none)
}

// dbState tracks one MariaDB version's server.
type dbState struct {
	busy   bool            // a database pass is running
	booted bool            // root logins set up
	made   map[string]bool // databases known to exist
	err    string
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
	return &Daemon{Root: root, Store: store, Sup: supervisor.New(), Web: &web.Server{}, Log: logger,
		git: gitstat.Cache{TTL: 8 * time.Second}}, nil
}

// Sync brings PHP pools and the web server in line with the config and the
// folders on disk. It is safe to call often: unchanged state does nothing.
func (d *Daemon) Sync() error {
	d.mu.Lock()
	defer d.mu.Unlock()
	cfg := d.Store.Get()
	source := d.sharedMariaDB(&cfg)
	installed := php.Installed()
	views := Resolve(cfg, project.Scan(cfg.ScanFolders), installed)
	fillRemote(d.Root, views)

	var errs []string
	want := map[string]bool{}
	phpVersions := PHPVersionsInUse(views, installed)
	adminerPHP := d.adminerPHP(cfg, views, installed)
	if adminerPHP != "" && !slices.Contains(phpVersions, adminerPHP) {
		phpVersions = append(phpVersions, adminerPHP) // Adminer needs a pool even with no site on it
	}
	if cfg.PHPOff {
		phpVersions = nil // switched off: every php* process is stopped below
	}
	for _, v := range phpVersions {
		spec, err := php.Prepare(d.Root, v, php.Options{Sendmail: d.sendmail(cfg)})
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

	login, err := mariadb.EnsureLogin(d.Root)
	if err != nil {
		errs = append(errs, err.Error())
	}
	wantDB := map[string]bool{}
	dbVersions := MariaDBVersionsInUse(cfg, views)
	if cfg.MariaDBOff {
		dbVersions = nil // stopped: every mariadb* process is stopped below
		d.dbMu.Lock()
		for _, st := range d.dbs {
			st.booted = false
		}
		d.dbMu.Unlock()
	}
	for _, version := range dbVersions {
		if version == cfg.MariaDB && source == "system" {
			d.ensureDatabases(version, views, login, true) // systemd runs it
			continue
		}
		port := mariadb.Port(version, cfg.MariaDB, cfg.Ports.MariaDB)
		if port == 0 {
			errs = append(errs, "unsupported MariaDB version "+version)
			continue
		}
		d.dbMu.Lock()
		st := d.state(version)
		if _, err := mariadb.Find(d.Root, version); err != nil {
			st.err = "not installed: install it from Services (forgesites db install " + version + ")"
			d.dbMu.Unlock()
			continue
		}
		if strings.HasPrefix(st.err, "not installed") {
			st.err = ""
		}
		d.dbMu.Unlock()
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
		d.ensureDatabases(version, views, login, false)
	}
	for _, name := range d.Sup.Names() {
		if strings.HasPrefix(name, "mariadb") && !wantDB[name] {
			d.Sup.Stop(name)
		}
	}

	errs = append(errs, d.syncServices(&cfg, views)...)

	// Environment variables first: the web server config points PHP at
	// these files, and PHP fails on a missing one.
	if err := d.writeEnv(views, cfg, login); err != nil {
		errs = append(errs, err.Error())
	}

	mailUI := 0
	if bin, err := mailpit.Find(d.Root); err == nil && !cfg.MailOff {
		_ = os.MkdirAll(mailpit.Dir(d.Root), 0o700) // for mail.db, even when Mailpit came from elsewhere
		d.Sup.Ensure(mailpit.Spec(d.Root, bin, cfg.Ports.SMTP, cfg.Ports.MailUI))
		mailUI = cfg.Ports.MailUI
	} else {
		d.Sup.Stop(mailpit.SpecName)
	}

	cf := web.Caddyfile(web.Options{
		HTTPPort: cfg.Ports.HTTP, HTTPSPort: cfg.Ports.HTTPS,
		Storage: paths.Caddy(d.Root), LogDir: paths.Logs(d.Root),
		MailUI: mailUI, TLD: cfg.TLD, Adminer: d.adminerRoute(cfg, adminerPHP, login),
	}, WebSites(d.Root, views, installed))
	if err := os.WriteFile(filepath.Join(d.Root, "Caddyfile"), []byte(cf), 0o600); err != nil {
		errs = append(errs, err.Error())
	}
	switch {
	case cfg.WebOff && d.webOn:
		if err := d.Web.Stop(); err != nil {
			errs = append(errs, err.Error())
		}
		d.webOn = false
	case !cfg.WebOff:
		if err := d.Web.Apply(cf); err != nil {
			errs = append(errs, err.Error())
		} else {
			d.webOn = true
		}
	}
	d.syncDNS(cfg)

	// Tell each site about its database server's state, then write the
	// WordPress sites' local config files.
	d.dbMu.Lock()
	for i, v := range views {
		if v.MariaDB.Version == "" {
			views[i].Problems = append(views[i].Problems, "No MariaDB yet: run Setup to pick the version to install")
			continue
		}
		if cfg.MariaDBOff {
			views[i].Problems = append(views[i].Problems, "MariaDB is stopped: start it from Services")
			continue
		}
		st := d.state(v.MariaDB.Version)
		switch {
		case mariadb.Downloading(d.Root, v.MariaDB.Version):
			views[i].Problems = append(views[i].Problems, "MariaDB "+v.MariaDB.Version+" is downloading")
		case st.err != "":
			views[i].Problems = append(views[i].Problems, "MariaDB "+v.MariaDB.Version+": "+st.err)
		}
	}
	d.dbMu.Unlock()
	if login.User != "" && cfg.MariaDB != "" {
		for i := range views {
			d.localConfig(&views[i], cfg, login, false)
		}
	}

	d.views, d.lastSync = views, time.Now()
	d.maybeClean(views)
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

// ensureDatabases waits for a version's server in the background, then
// creates the missing databases of the sites that use it. One pass per
// version runs at a time; the next sync picks up whatever it missed.
func (d *Daemon) ensureDatabases(version string, views []SiteView, login mariadb.Login, system bool) {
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
		err := d.databasePass(version, st, missing, login, system)
		d.dbMu.Lock()
		defer d.dbMu.Unlock()
		st.busy, st.err = false, ""
		if err != nil {
			st.err = err.Error()
			d.Log.Printf("MariaDB %s: %v", version, err)
		}
	}()
}

func (d *Daemon) databasePass(version string, st *dbState, missing []string, login mariadb.Login, system bool) error {
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	var c mariadb.Client
	if system {
		c = mariadb.SystemClient(login)
		if c.Socket == "" {
			return errors.New("isn't running; start it with `sudo systemctl start mariadb`")
		}
		d.dbMu.Lock()
		booted := st.booted
		d.dbMu.Unlock()
		if !booted {
			port, err := c.ServerPort(ctx)
			if err != nil {
				return errors.New("ForgeSites can't log in yet; run Setup again (it creates ForgeSites' MariaDB user)")
			}
			if cfg := d.Store.Get(); port > 0 && port != cfg.Ports.MariaDB {
				_ = d.Store.Update(func(c *config.Config) error { c.Ports.MariaDB = port; return nil })
			}
			d.dbMu.Lock()
			st.booted = true
			d.dbMu.Unlock()
		}
	} else {
		r, err := mariadb.Find(d.Root, version)
		if err != nil {
			return err
		}
		c = mariadb.NewClient(d.Root, r)
		if err := c.WaitReady(60 * time.Second); err != nil {
			return err
		}
		d.dbMu.Lock()
		booted := st.booted
		d.dbMu.Unlock()
		if !booted {
			if err := c.Bootstrap(ctx, login); err != nil {
				return err
			}
			d.dbMu.Lock()
			st.booted = true
			d.dbMu.Unlock()
		}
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

// Status for `forgesites status` and the app.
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
			Default: version == cfg.MariaDB, Ready: st.booted && st.err == "",
			Downloading: mariadb.Downloading(d.Root, version), Error: st.err})
	}
	source := d.dbSource
	d.dbMu.Unlock()
	set := api.Settings{DefaultPHP: cfg.DefaultPHP, MariaDB: cfg.MariaDB, ScanFolders: cfg.ScanFolders,
		TLD: cfg.TLD, HTTPPort: cfg.Ports.HTTP, HTTPSPort: cfg.Ports.HTTPS, DNSPort: cfg.Ports.DNS}
	inst := mariadb.Installed(d.Root)
	sysVersion := ""
	if sys, err := mariadb.FindSystem(); err == nil {
		sysVersion = sys.Version
		if !slices.Contains(inst, sys.Version) {
			inst = append(inst, sys.Version)
		}
	}
	st := Status{Version: api.Version, Settings: set, MariaDBInstalled: inst, Root: d.Root, LastSync: d.lastSync, LastErr: d.lastErr,
		PHP: php.Installed(), Procs: d.Sup.States(), Sites: len(d.views), MariaDB: dbs,
		MariaDBSource: source, MariaDBSystem: sysVersion, MariaDBOff: cfg.MariaDBOff,
		Parts: api.Parts{Web: !cfg.WebOff, DNS: !cfg.DNSOff, PHP: !cfg.PHPOff, Mail: !cfg.MailOff,
			Redis: cfg.RedisOn, Search: cfg.SearchOn}}
	if d.Jobs != nil {
		st.Jobs = d.Jobs.List()
	}
	if l, err := mariadb.EnsureLogin(d.Root); err == nil {
		st.DBUser, st.DBPassword = l.User, l.Password
	}
	if !cfg.WebOff && st.DBUser != "" && d.adminerPHP(cfg, d.views, st.PHP) != "" {
		st.Adminer = "http://" + adminer.Host + "." + cfg.TLD
		if cfg.Ports.HTTP != 80 {
			st.Adminer += fmt.Sprintf(":%d", cfg.Ports.HTTP)
		}
	}
	st.Lando = d.landoApps()
	st.Shares = d.Shares()
	st.Mail.SMTP = fmt.Sprintf("127.0.0.1:%d", cfg.Ports.SMTP)
	st.Mail.UIPort = cfg.Ports.MailUI
	if _, err := mailpit.Find(d.Root); err == nil {
		st.Mail.Installed = true
		st.Mail.URL = "http://mailpit." + cfg.TLD
		if cfg.Ports.HTTP != 80 {
			st.Mail.URL += fmt.Sprintf(":%d", cfg.Ports.HTTP)
		}
		for _, p := range st.Procs {
			if p.Name == mailpit.SpecName {
				st.Mail.Running = p.Running
				if !p.Running {
					st.Mail.Error = strings.TrimSpace(p.LastErr + "\n" + logTail(filepath.Join(paths.Logs(d.Root), "mailpit.log"), 6))
				} else if err := mailpit.Check(cfg.Ports.MailUI); err != nil {
					st.Mail.Running = false
					st.Mail.Error = err.Error() + "\n" + logTail(filepath.Join(paths.Logs(d.Root), "mailpit.log"), 6)
				}
			}
		}
	}
	st.Redis, st.Search = d.serviceStatus(cfg, st.Procs)
	st.Leftovers = d.Leftovers()
	st.OtherWeb = OtherWeb()
	return st
}

// Run syncs, serves the API, re-syncs every interval (to pick up new folders)
// and stops everything when ctx ends.
func (d *Daemon) Run(ctx context.Context, interval time.Duration) error {
	for _, dir := range []string{d.Root, paths.Run(d.Root), paths.Logs(d.Root)} {
		if _, err := paths.Ensure(dir); err != nil {
			return err
		}
	}
	if d.Jobs == nil {
		m, err := jobs.Open(paths.Jobs(d.Root))
		if err != nil {
			return err
		}
		d.Jobs = m
	}
	token, err := EnsureToken(d.Root)
	if err != nil {
		return err
	}
	// The API comes up first, so the app can show everything at once; the
	// parts (web, DNS, PHP, Mailpit) follow in the first sync.
	cfg := d.Store.Get()
	stopAPI, err := d.serveAPI(fmt.Sprintf("127.0.0.1:%d", cfg.Ports.API), token)
	if err != nil {
		return err
	}
	defer stopAPI()
	go func() {
		if err := d.Sync(); err != nil {
			d.Log.Printf("sync: %v", err)
		}
	}()

	t := time.NewTicker(interval)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			d.Log.Printf("stopping")
			d.stopAllShares()
			d.Sup.StopAll()
			_ = d.Web.Stop()
			d.mu.Lock()
			if d.dns != nil {
				d.dns.Stop()
			}
			d.mu.Unlock()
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

// logTail returns the last n lines of a log file.
func logTail(path string, n int) string {
	data, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	lines := strings.Split(strings.TrimSpace(string(data)), "\n")
	if len(lines) > n {
		lines = lines[len(lines)-n:]
	}
	return strings.Join(lines, "\n")
}

// syncDNS starts or stops the .test DNS server; call with d.mu held.
func (d *Daemon) syncDNS(cfg config.Config) {
	switch {
	case cfg.DNSOff && d.dns != nil:
		d.dns.Stop()
		d.dns = nil
	case !cfg.DNSOff && d.dns == nil:
		srv := dnsserver.New(cfg.TLD)
		if err := srv.Start(fmt.Sprintf("127.0.0.1:%d", cfg.Ports.DNS)); err != nil {
			d.Log.Printf("dns: %v (.%s names will not resolve inside WSL)", err, cfg.TLD)
			return
		}
		d.dns = srv
	}
}

// writeEnv writes each PHP site's environment variables file (see siteenv)
// and notes it on the view.
func (d *Daemon) writeEnv(views []SiteView, cfg config.Config, login mariadb.Login) error {
	secret, err := d.secret()
	if err != nil {
		return err
	}
	var errs []string
	for i, v := range views {
		if v.Kind == project.Node {
			continue
		}
		vals := siteenv.Values{Site: v.Name, URL: v.URL, SMTPPort: cfg.Ports.SMTP,
			Pantheon: v.PantheonEnv, PantheonID: v.Pantheon, Secret: secret}
		if sv := v.Services; sv != nil {
			if sv.RedisPrefix != "" {
				vals.RedisPort, vals.RedisDB, vals.RedisPrefix = cfg.Ports.Redis, sv.RedisDB, sv.RedisPrefix
			}
			if sv.IndexPrefix != "" {
				vals.SearchURL, vals.IndexPrefix = fmt.Sprintf("http://127.0.0.1:%d", cfg.Ports.Search), sv.IndexPrefix
			}
		}
		if v.DB != "" && login.User != "" {
			vals.DBName, vals.DBUser, vals.DBPassword, vals.DBHost = v.DB, login.User, login.Password, v.DBHost
		}
		var consts map[string]string
		if v.Kind == project.WordPress {
			if ms := siteMultisite(v); ms.Multisite {
				views[i].Multisite = true
				host := urlHost(v.URL)
				if ms.Domain != "" && ms.Domain != host {
					// wp-config.php names the live domain: the local one goes
					// first (this file loads before it).
					consts = map[string]string{"DOMAIN_CURRENT_SITE": host}
				}
				if strings.Contains(strings.TrimPrefix(strings.TrimPrefix(v.URL, "https://"), "http://"), ":") {
					views[i].Problems = append(views[i].Problems, "WordPress multisite needs the web server on ports 80 and 443 (Services page)")
				}
			}
		}
		if vals.SearchURL != "" && v.Kind == project.WordPress {
			// ElasticPress, the way Pantheon sets it: before wp-config.php,
			// so a committed config that leaves them to the host works.
			if consts == nil {
				consts = map[string]string{}
			}
			consts["EP_HOST"] = vals.SearchURL + "/"
			consts["EP_INDEX_PREFIX"] = vals.IndexPrefix
		}
		file := paths.SiteEnv(d.Root, v.Name)
		if err := siteenv.Write(file, v.Name, siteenv.Vars(vals), consts); err != nil {
			errs = append(errs, err.Error())
			continue
		}
		views[i].EnvFile = file
	}
	if len(errs) > 0 {
		return errors.New(strings.Join(errs, "; "))
	}
	return nil
}
