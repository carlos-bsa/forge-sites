package daemon

import (
	"io"
	"log"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"forgesites/internal/config"
	"forgesites/internal/paths"
	"forgesites/internal/search"
)

func TestCleanupGoneSite(t *testing.T) {
	root, sites := t.TempDir(), t.TempDir()
	for _, s := range []string{"alpha", "beta", "beta-shop"} {
		_ = os.MkdirAll(filepath.Join(sites, s), 0o755)
		_ = os.WriteFile(filepath.Join(sites, s, "index.php"), []byte("<?php"), 0o644)
	}
	d, err := New(root, log.New(io.Discard, "", 0))
	if err != nil {
		t.Fatal(err)
	}
	d.Web = &fakeWeb{}
	defer d.Sup.StopAll()
	_ = d.Store.Update(func(c *config.Config) error {
		c.Ports.DNS = 53997
		c.DNSOff, c.PHPOff, c.MailOff = true, true, true
		c.ScanFolders = []string{sites}
		c.RedisDBs = map[string]int{"alpha": 1, "beta": 2}
		c.Sites = []config.Site{{Name: "beta", Path: filepath.Join(sites, "beta"), Secure: true}}
		return nil
	})
	_ = d.Sync()
	_ = os.MkdirAll(paths.Logs(root), 0o700)
	write := func(p string) { _ = os.MkdirAll(filepath.Dir(p), 0o700); _ = os.WriteFile(p, []byte("x"), 0o600) }
	for _, s := range []string{"alpha", "beta"} {
		write(paths.SiteErrorLog(root, s))
		write(paths.SiteAccessLog(root, s))
		write(filepath.Join(paths.Snapshots(root, s), "snap.sql.gz"))
	}
	write(filepath.Join(paths.Logs(root), "site-beta-2026-12-01T10-00-00.000.log"))
	write(filepath.Join(paths.Logs(root), "site-beta-shop.log")) // another site's log
	write(paths.SiteEnv(root, "gamma"))                          // a site gone before 0.18

	dbExistsFunc = func(*Daemon, config.Config, string, string) (bool, error) { return true, nil }
	dropped := ""
	dropDBFunc = func(_ *Daemon, _ config.Config, _, db string) error { dropped = db; return nil }
	defer func() { dbExistsFunc, dropDBFunc = nil, nil }()

	now := time.Now()
	if err := d.cleanPass(d.Views(), now); err != nil {
		t.Fatal(err)
	}
	_ = os.RemoveAll(filepath.Join(sites, "beta"))
	_ = d.Sync()
	// Not yet: it has only just gone.
	if err := d.cleanPass(d.Views(), now.Add(10*time.Minute)); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(paths.SiteErrorLog(root, "beta")); err != nil {
		t.Fatal("cleaned too early")
	}
	// An unreadable sites folder stops everything.
	_ = d.Store.Update(func(c *config.Config) error { c.ScanFolders = []string{sites, "/nonexistent"}; return nil })
	_ = d.cleanPass(d.Views(), now.Add(2*time.Hour))
	if _, err := os.Stat(paths.SiteErrorLog(root, "beta")); err != nil {
		t.Fatal("cleaned while a sites folder was missing")
	}
	_ = d.Store.Update(func(c *config.Config) error { c.ScanFolders = []string{sites}; return nil })

	if err := d.cleanPass(d.Views(), now.Add(2*time.Hour)); err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{paths.SiteErrorLog(root, "beta"), paths.SiteAccessLog(root, "beta"),
		filepath.Join(paths.Logs(root), "site-beta-2026-12-01T10-00-00.000.log")} {
		if _, err := os.Stat(p); err == nil {
			t.Errorf("%s left", p)
		}
	}
	for _, p := range []string{paths.SiteErrorLog(root, "alpha"), filepath.Join(paths.Logs(root), "site-beta-shop.log"),
		filepath.Join(paths.Snapshots(root, "beta"), "snap.sql.gz")} {
		if _, err := os.Stat(p); err != nil {
			t.Errorf("%s removed", p)
		}
	}
	if _, ok := d.Store.Get().Site("beta"); ok {
		t.Error("beta's settings kept")
	}
	if _, err := os.Stat(paths.SiteEnv(root, "gamma")); err == nil {
		t.Error("gamma (gone before 0.18) must go too")
	}
	left := d.Leftovers()
	if len(left) != 1 || left[0].Site != "beta" || left[0].DB != "beta" || left[0].Snapshots != 1 {
		t.Fatalf("leftovers %+v", left)
	}

	req := httptest.NewRequest("DELETE", "/v1/leftovers/beta", nil)
	req.SetPathValue("name", "beta")
	rec := httptest.NewRecorder()
	d.handleDeleteLeftover(rec, req)
	if rec.Code != 200 || dropped != "beta" {
		t.Fatalf("delete: %d %s dropped=%q", rec.Code, rec.Body, dropped)
	}
	if _, err := os.Stat(paths.Snapshots(root, "beta")); err == nil {
		t.Error("snapshots kept")
	}
	dbExistsFunc = func(*Daemon, config.Config, string, string) (bool, error) { return false, nil }
	_ = d.cleanPass(d.Views(), now.Add(2*time.Hour))
	if len(d.Leftovers()) != 0 {
		t.Fatalf("leftovers after delete: %+v", d.Leftovers())
	}
	// A day after it went, the database and snapshots go by themselves.
	dbExistsFunc = func(*Daemon, config.Config, string, string) (bool, error) { return true, nil }
	_ = os.RemoveAll(filepath.Join(sites, "alpha"))
	_ = d.Sync()
	_ = d.cleanPass(d.Views(), now.Add(3*time.Hour))
	if len(d.Leftovers()) != 1 || dropped != "beta" {
		t.Fatalf("alpha must wait a day: %+v %q", d.Leftovers(), dropped)
	}
	_ = d.cleanPass(d.Views(), now.Add(27*time.Hour))
	if dropped != "alpha" {
		t.Fatalf("database not dropped after a day: %q", dropped)
	}
	if _, err := os.Stat(paths.Snapshots(root, "alpha")); err == nil {
		t.Error("snapshots kept after a day")
	}
	if len(d.Leftovers()) != 0 {
		t.Fatalf("leftovers after a day: %+v", d.Leftovers())
	}
}

func TestGoneIndexes(t *testing.T) {
	alive := map[string]SiteView{"acme-shop": {Name: "acme-shop"}}
	got := goneIndexes([]string{"acme-acmetest-post-1", "acme-shop-acmeshoptest-post-1", "other-post-1"}, "acme", alive)
	if len(got) != 1 || got[0] != "acme-acmetest-post-1" {
		t.Fatalf("got %v", got)
	}
	_ = search.Prefix
}
