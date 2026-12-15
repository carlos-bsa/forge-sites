package daemon

import (
	"fmt"
	"io"
	"log"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"forgesites/internal/config"
	"forgesites/internal/paths"
	"forgesites/internal/redis"
)

func TestRedisPart(t *testing.T) {
	if _, err := redis.Find(); err != nil {
		t.Skip("redis-server not installed")
	}
	root := t.TempDir()
	sites := t.TempDir()
	for _, s := range []string{"alpha", "beta"} {
		_ = os.MkdirAll(filepath.Join(sites, s), 0o755)
		_ = os.WriteFile(filepath.Join(sites, s, "index.php"), []byte("<?php echo 1;"), 0o644)
	}
	d, err := New(root, log.New(io.Discard, "", 0))
	if err != nil {
		t.Fatal(err)
	}
	d.Web = &fakeWeb{}
	defer d.Sup.StopAll()
	_ = d.Store.Update(func(c *config.Config) error {
		c.Ports.DNS = 53998
		c.Ports.Redis = 46380
		c.DNSOff, c.PHPOff, c.MailOff = true, true, true
		c.ScanFolders = []string{sites}
		return nil
	})
	_ = d.Sync()
	if st := d.Status(); st.Parts.Redis || st.Redis.Running {
		t.Fatalf("Redis must start off: %+v", st.Redis)
	}

	rec := httptest.NewRecorder()
	d.handleParts(rec, httptest.NewRequest("POST", "/v1/parts", strings.NewReader(`{"redis":true}`)))
	if rec.Code != 200 {
		t.Fatalf("status %d: %s", rec.Code, rec.Body)
	}
	deadline := time.Now().Add(10 * time.Second)
	for !d.Status().Redis.Ready {
		if time.Now().After(deadline) {
			t.Fatalf("Redis never got ready: %+v", d.Status().Redis)
		}
		time.Sleep(100 * time.Millisecond)
	}
	dbs := d.Store.Get().RedisDBs
	if dbs["alpha"] == 0 || dbs["beta"] == 0 || dbs["alpha"] == dbs["beta"] {
		t.Fatalf("each site needs its own database: %v", dbs)
	}
	env, _ := os.ReadFile(paths.SiteEnv(root, "beta"))
	for _, want := range []string{"'FORGESITES_REDIS_PORT' => '46380'", "'FORGESITES_REDIS_PREFIX' => 'beta:'"} {
		if !strings.Contains(string(env), want) {
			t.Errorf("env lacks %s:\n%s", want, env)
		}
	}
	for _, v := range d.views {
		if v.Services == nil || v.Services.RedisDB != dbs[v.Name] {
			t.Errorf("%s: services %+v", v.Name, v.Services)
		}
	}

	// Flush empties only that site's database.
	if cli, err := exec.LookPath("redis-cli"); err == nil {
		set := func(db int) {
			if out, err := exec.Command(cli, "-p", "46380", "-n", fmt.Sprint(db), "SET", "k", "v").CombinedOutput(); err != nil {
				t.Fatalf("%v %s", err, out)
			}
		}
		set(dbs["alpha"])
		set(dbs["beta"])
		req := httptest.NewRequest("POST", "/v1/sites/beta/redis/flush", nil)
		req.SetPathValue("name", "beta")
		rec = httptest.NewRecorder()
		d.handleRedisFlush(rec, req)
		if rec.Code != 200 {
			t.Fatalf("flush: %d %s", rec.Code, rec.Body)
		}
		get := func(db int) string {
			out, _ := exec.Command(cli, "-p", "46380", "-n", fmt.Sprint(db), "GET", "k").Output()
			return strings.TrimSpace(string(out))
		}
		if get(dbs["beta"]) != "" || get(dbs["alpha"]) != "v" {
			t.Fatalf("flush hit the wrong database: alpha=%q beta=%q", get(dbs["alpha"]), get(dbs["beta"]))
		}
	}

	rec = httptest.NewRecorder()
	d.handleParts(rec, httptest.NewRequest("POST", "/v1/parts", strings.NewReader(`{"redis":false}`)))
	if st := d.Status(); st.Redis.Running || redis.Ping(46380, 200*time.Millisecond) == nil {
		t.Fatal("Redis still runs after Turn Off")
	}
	env, _ = os.ReadFile(paths.SiteEnv(root, "beta"))
	if strings.Contains(string(env), "REDIS") {
		t.Errorf("Redis settings stay after Turn Off:\n%s", env)
	}
	if d.Store.Get().RedisDBs["alpha"] != dbs["alpha"] {
		t.Error("database numbers must be kept")
	}
}
