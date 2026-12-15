package daemon

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"

	"forgesites/internal/api"
	"forgesites/internal/config"
	"forgesites/internal/mariadb"
	"forgesites/internal/paths"
	"forgesites/internal/redis"
	"forgesites/internal/search"
)

// When a site's folder is gone, ForgeSites clears what it kept for it: logs,
// the env file, finished jobs, its Redis database and search indexes, and
// its entry in config.json. That waits until the folder has been missing for
// GoneAfter (a folder being renamed, re-cloned or on a drive that isn't
// mounted yet comes back), and nothing runs while a sites folder can't be
// read. The database and the snapshots follow a day later (listed as
// Leftovers until then, with Delete Now).

// GoneAfter is how long a site's folder must be missing before cleanup;
// DeleteAfter before its database and snapshots go too (Carlos chose
// automatic deletion, 2026-12-11).
var (
	GoneAfter   = time.Hour
	DeleteAfter = 24 * time.Hour
)

// cleanEvery spaces out the background passes.
const cleanEvery = 5 * time.Minute

type knownSite struct {
	DB      string    `json:"db,omitempty"`
	MariaDB string    `json:"mariadb,omitempty"`
	Seen    time.Time `json:"seen"`
	Cleaned bool      `json:"cleaned,omitempty"`
}

type cleaner struct {
	mu        sync.Mutex
	last      time.Time
	running   bool
	leftovers []api.Leftover
	pass      sync.Mutex // one pass at a time (background, Delete Now)
}

func knownFile(root string) string { return filepath.Join(root, "sites-known.json") }

func loadKnown(root string) map[string]knownSite {
	m := map[string]knownSite{}
	if b, err := os.ReadFile(knownFile(root)); err == nil {
		_ = json.Unmarshal(b, &m)
	}
	return m
}

func saveKnown(root string, m map[string]knownSite) error {
	b, _ := json.MarshalIndent(m, "", "  ")
	tmp := knownFile(root) + ".tmp"
	if err := os.WriteFile(tmp, append(b, '\n'), 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, knownFile(root))
}

// maybeClean starts a cleanup pass in the background, at most every few
// minutes.
func (d *Daemon) maybeClean(views []SiteView) {
	d.clean.mu.Lock()
	if d.clean.running || time.Since(d.clean.last) < cleanEvery {
		d.clean.mu.Unlock()
		return
	}
	d.clean.running = true
	d.clean.mu.Unlock()
	go func() {
		err := d.cleanPass(views, time.Now())
		d.clean.mu.Lock()
		d.clean.running, d.clean.last = false, time.Now()
		d.clean.mu.Unlock()
		if err != nil {
			d.Log.Printf("cleanup: %v", err)
		}
	}()
}

var (
	rolledLog = regexp.MustCompile(`^site-(.+)-\d{4}-\d{2}-\d{2}T[0-9.\-]+\.log(\.gz)?$`)
	siteLog   = regexp.MustCompile(`^(php|site|share)-(.+)\.log$`)
)

// siteNamesOnDisk finds every site name ForgeSites keeps something for.
func (d *Daemon) siteNamesOnDisk(cfg config.Config) map[string]bool {
	names := map[string]bool{}
	ok := func(n string) {
		if config.ValidLabel(n) {
			names[n] = true
		}
	}
	if ents, err := os.ReadDir(paths.Logs(d.Root)); err == nil {
		for _, e := range ents {
			if m := rolledLog.FindStringSubmatch(e.Name()); m != nil {
				ok(m[1])
			} else if m := siteLog.FindStringSubmatch(e.Name()); m != nil {
				ok(m[2])
			}
		}
	}
	if ents, err := os.ReadDir(filepath.Dir(paths.SiteEnv(d.Root, "x"))); err == nil {
		for _, e := range ents {
			if n, found := strings.CutSuffix(e.Name(), ".php"); found {
				ok(n)
			}
		}
	}
	if ents, err := os.ReadDir(filepath.Dir(paths.Snapshots(d.Root, "x"))); err == nil {
		for _, e := range ents {
			if e.IsDir() {
				ok(e.Name())
			}
		}
	}
	if d.Jobs != nil {
		for _, j := range d.Jobs.List() {
			ok(j.Site)
		}
	}
	for n := range cfg.RedisDBs {
		ok(n)
	}
	for _, s := range cfg.Sites {
		ok(s.Name)
	}
	return names
}

// siteFiles are the files a gone site leaves in logs and env.
func (d *Daemon) siteFiles(name string) []string {
	files := []string{paths.SiteErrorLog(d.Root, name), paths.SiteAccessLog(d.Root, name),
		filepath.Join(paths.Logs(d.Root), "share-"+name+".log"), paths.SiteEnv(d.Root, name)}
	if ents, err := os.ReadDir(paths.Logs(d.Root)); err == nil {
		for _, e := range ents {
			if m := rolledLog.FindStringSubmatch(e.Name()); m != nil && m[1] == name {
				files = append(files, filepath.Join(paths.Logs(d.Root), e.Name()))
			}
		}
	}
	return files
}

func folderExists(p string) bool {
	st, err := os.Stat(p)
	return err == nil && st.IsDir()
}

// cleanPass is one cleanup run.
func (d *Daemon) cleanPass(views []SiteView, now time.Time) error {
	d.clean.pass.Lock()
	defer d.clean.pass.Unlock()
	cfg := d.Store.Get()
	for _, f := range cfg.ScanFolders {
		if _, err := os.ReadDir(f); err != nil {
			return nil // a sites folder can't be read now: don't take anything for gone
		}
	}
	known := loadKnown(d.Root)
	alive := map[string]SiteView{}
	for _, v := range views {
		if folderExists(v.Path) {
			alive[v.Name] = v
			known[v.Name] = knownSite{DB: v.DB, MariaDB: v.MariaDB.Version, Seen: now}
		}
	}
	for n := range d.siteNamesOnDisk(cfg) {
		if _, ok := known[n]; !ok && alive[n].Name == "" {
			known[n] = knownSite{Seen: now} // found without a site: wait as for any other
		}
	}

	var errs []string
	redisUp := cfg.RedisOn && redis.Ping(cfg.Ports.Redis, time.Second) == nil
	_, searchErr := search.Ping(cfg.Ports.Search, time.Second)
	searchUp := cfg.SearchOn && searchErr == nil
	var indexes []string
	if searchUp {
		indexes, _ = search.Indexes(cfg.Ports.Search, 5*time.Second)
	}
	var leftovers []api.Leftover
	var drop []string
	for name, k := range known {
		if alive[name].Name != "" || now.Sub(k.Seen) < GoneAfter {
			continue
		}
		if !k.Cleaned {
			n := 0
			for _, f := range d.siteFiles(name) {
				if os.Remove(f) == nil {
					n++
				}
			}
			if d.Jobs != nil {
				n += d.Jobs.Forget(name)
			}
			err := d.Store.Update(func(c *config.Config) error {
				c.Sites = slices.DeleteFunc(c.Sites, func(s config.Site) bool { return s.Name == name && !folderExists(s.Path) })
				return nil
			})
			if err != nil {
				errs = append(errs, err.Error())
				continue
			}
			k.Cleaned = true
			d.Log.Printf("cleanup: %s has been gone since %s; removed %d files and its settings", name, k.Seen.Format(time.RFC3339), n)
		}
		// Redis and search indexes need their server; they wait for it.
		cfg = d.Store.Get()
		if db, ok := cfg.RedisDBs[name]; ok && redisUp {
			if err := redis.Flush(cfg.Ports.Redis, db, 3*time.Second); err == nil {
				_ = d.Store.Update(func(c *config.Config) error { delete(c.RedisDBs, name); return nil })
			} else {
				errs = append(errs, err.Error())
			}
		}
		if searchUp {
			for _, ix := range goneIndexes(indexes, name, alive) {
				if err := search.DeleteIndex(cfg.Ports.Search, ix, 10*time.Second); err != nil {
					errs = append(errs, err.Error())
				}
			}
		}
		// What stays until the user deletes it.
		left := api.Leftover{Site: name, Since: k.Seen, DeleteAt: k.Seen.Add(DeleteAfter),
			Snapshots: countFiles(paths.Snapshots(d.Root, name))}
		if k.DB != "" && !dbInUse(alive, k.DB, k.MariaDB) {
			switch exists, err := d.dbExists(cfg, k.MariaDB, k.DB); {
			case err != nil || exists:
				left.DB, left.MariaDB = k.DB, k.MariaDB // unreachable now: keep listing it
			default:
				k.DB = "" // dropped by someone else
			}
		}
		if (left.DB != "" || left.Snapshots > 0) && !now.Before(left.DeleteAt) {
			if err := d.deleteLeftover(cfg, left); err != nil {
				errs = append(errs, err.Error())
			} else {
				d.Log.Printf("cleanup: %s has been gone a day; deleted its database %q and %d snapshots", name, left.DB, left.Snapshots)
				left.DB, left.Snapshots, k.DB = "", 0, ""
			}
		}
		known[name] = k
		_, redisLeft := d.Store.Get().RedisDBs[name]
		if left.DB != "" || left.Snapshots > 0 {
			leftovers = append(leftovers, left)
		} else if !redisLeft {
			drop = append(drop, name)
		}
	}
	for _, n := range drop {
		delete(known, n)
	}
	sort.Slice(leftovers, func(i, j int) bool { return leftovers[i].Site < leftovers[j].Site })
	d.clean.mu.Lock()
	d.clean.leftovers = leftovers
	d.clean.mu.Unlock()
	if err := saveKnown(d.Root, known); err != nil {
		errs = append(errs, err.Error())
	}
	if len(errs) > 0 {
		return errors.New(strings.Join(errs, "; "))
	}
	return nil
}

// goneIndexes are the indexes with a gone site's prefix, leaving out any
// that belong to a live site with a longer name (acme- vs acme-shop-).
func goneIndexes(indexes []string, name string, alive map[string]SiteView) []string {
	var out []string
	for _, ix := range indexes {
		if !strings.HasPrefix(ix, search.Prefix(name)) {
			continue
		}
		theirs := false
		for other := range alive {
			if len(other) > len(name) && strings.HasPrefix(ix, search.Prefix(other)) {
				theirs = true
			}
		}
		if !theirs {
			out = append(out, ix)
		}
	}
	return out
}

func dbInUse(alive map[string]SiteView, db, version string) bool {
	for _, v := range alive {
		if v.DB == db && v.MariaDB.Version == version {
			return true
		}
	}
	return false
}

func countFiles(dir string) int {
	ents, _ := os.ReadDir(dir)
	n := 0
	for _, e := range ents {
		if !e.IsDir() {
			n++
		}
	}
	return n
}

// dbClient reaches one MariaDB version as ForgeSites' user.
func (d *Daemon) dbClient(cfg config.Config, version string) (mariadb.Client, error) {
	login, err := mariadb.EnsureLogin(d.Root)
	if err != nil {
		return mariadb.Client{}, err
	}
	d.dbMu.Lock()
	source := d.dbSource
	d.dbMu.Unlock()
	if version == cfg.MariaDB && source == "system" {
		c := mariadb.SystemClient(login)
		if c.Socket == "" {
			return c, fmt.Errorf("MariaDB %s isn't running", version)
		}
		return c, nil
	}
	rel, err := mariadb.Find(d.Root, version)
	if err != nil {
		return mariadb.Client{}, err
	}
	c := mariadb.NewClient(d.Root, rel)
	if err := c.WaitReady(2 * time.Second); err != nil {
		return c, fmt.Errorf("MariaDB %s isn't running", version)
	}
	return c, nil
}

// dbExistsFunc is swapped in tests.
var dbExistsFunc func(d *Daemon, cfg config.Config, version, db string) (bool, error)

func (d *Daemon) dbExists(cfg config.Config, version, db string) (bool, error) {
	if dbExistsFunc != nil {
		return dbExistsFunc(d, cfg, version, db)
	}
	c, err := d.dbClient(cfg, version)
	if err != nil {
		return false, err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	dbs, err := c.Databases(ctx)
	if err != nil {
		return false, err
	}
	return slices.Contains(dbs, db), nil
}

// Leftovers is the list for Status.
func (d *Daemon) Leftovers() []api.Leftover {
	d.clean.mu.Lock()
	defer d.clean.mu.Unlock()
	return slices.Clone(d.clean.leftovers)
}

// dropDBFunc is swapped in tests.
var dropDBFunc func(d *Daemon, cfg config.Config, version, db string) error

// handleDeleteLeftover deletes a gone site's database and snapshots.
func (d *Daemon) handleDeleteLeftover(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	var left *api.Leftover
	for _, l := range d.Leftovers() {
		if l.Site == name {
			left = &l
		}
	}
	if left == nil {
		reply(w, nil, badRequest(fmt.Errorf("%s has nothing left to delete", name)))
		return
	}
	if err := d.deleteLeftover(d.Store.Get(), *left); err != nil {
		reply(w, nil, err)
		return
	}
	known := loadKnown(d.Root)
	if k, ok := known[name]; ok {
		k.DB = ""
		known[name] = k
		_ = saveKnown(d.Root, known)
	}
	d.Log.Printf("cleanup: deleted %s's database %q and snapshots", name, left.DB)
	err := d.cleanPass(d.Views(), time.Now())
	reply(w, nil, err)
}

// deleteLeftover drops a gone site's database (unless a site uses it again)
// and removes its snapshots.
func (d *Daemon) deleteLeftover(cfg config.Config, left api.Leftover) error {
	if left.DB != "" {
		if dbInUse(d.aliveViews(), left.DB, left.MariaDB) {
			return badRequest(fmt.Errorf("database %s is used by a site again", left.DB))
		}
		var err error
		if dropDBFunc != nil {
			err = dropDBFunc(d, cfg, left.MariaDB, left.DB)
		} else {
			err = d.dropDB(cfg, left.MariaDB, left.DB)
		}
		if err != nil {
			return err
		}
	}
	return os.RemoveAll(paths.Snapshots(d.Root, left.Site))
}

func (d *Daemon) aliveViews() map[string]SiteView {
	out := map[string]SiteView{}
	for _, v := range d.Views() {
		if folderExists(v.Path) {
			out[v.Name] = v
		}
	}
	return out
}

func (d *Daemon) dropDB(cfg config.Config, version, db string) error {
	if !mariadb.ValidDBName(db) {
		return fmt.Errorf("invalid database name %q", db)
	}
	c, err := d.dbClient(cfg, version)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	_, err = c.Exec(ctx, "DROP DATABASE IF EXISTS `"+db+"`")
	return err
}
