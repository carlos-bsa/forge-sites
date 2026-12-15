package web

import (
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestCaddyfileSubdirAdapts(t *testing.T) {
	cf := Caddyfile(Options{HTTPPort: 80, HTTPSPort: 443, TLD: "test", Storage: "/tmp/caddy"},
		[]Site{{Name: "net", Domains: []string{"net.test"}, Root: "/srv/net", Socket: "/run/php.sock", WordPress: true, Subdir: true}})
	if !strings.Contains(cf, "rewrite @msdir {re.msdir.1}") {
		t.Fatalf("no subdirectory rules:\n%s", cf)
	}
	if _, err := Adapt(cf); err != nil {
		t.Fatalf("%v\n%s", err, cf)
	}
}

// TestSubdirServes runs Caddy with php-fpm (FORGESITES_TEST_PHPFPM=/usr/sbin/php-fpm8.3)
// against a fake WordPress tree and checks the subdirectory rules.
func TestSubdirServes(t *testing.T) {
	fpm := os.Getenv("FORGESITES_TEST_PHPFPM")
	if fpm == "" {
		t.Skip("FORGESITES_TEST_PHPFPM not set")
	}
	dir := t.TempDir()
	os.Chmod(dir, 0o755)
	root := filepath.Join(dir, "www")
	files := map[string]string{
		"index.php":               "<?php echo 'index ', $_SERVER['REQUEST_URI'];",
		"wp-login.php":            "<?php echo 'login ', $_SERVER['REQUEST_URI'];",
		"wp-admin/index.php":      "<?php echo 'admin ', $_SERVER['REQUEST_URI'];",
		"wp-admin/options.php":    "<?php echo 'options';",
		"wp-content/themes/a.css": "css",
		"wp-includes/js/a.js":     "js",
		"real/page.txt":           "real",
	}
	for name, body := range files {
		p := filepath.Join(root, name)
		os.MkdirAll(filepath.Dir(p), 0o755)
		os.WriteFile(p, []byte(body), 0o644)
	}
	sock := filepath.Join(dir, "php.sock")
	conf := filepath.Join(dir, "fpm.conf")
	os.WriteFile(conf, []byte(fmt.Sprintf("[global]\nerror_log=%s/fpm.log\ndaemonize=no\n[www]\nuser=root\nlisten=%s\npm=static\npm.max_children=2\n", dir, sock)), 0o644)
	cmd := exec.Command(fpm, "-R", "-y", conf)
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	defer cmd.Process.Kill()
	for i := 0; i < 50; i++ {
		if _, err := os.Stat(sock); err == nil {
			break
		}
		time.Sleep(100 * time.Millisecond)
	}
	srv := &Server{}
	cf := Caddyfile(Options{HTTPPort: 18481, HTTPSPort: 18482, TLD: "test", Storage: filepath.Join(dir, "caddy")},
		[]Site{{Name: "net", Domains: []string{"net.test"}, Root: root, Socket: sock, WordPress: true, Subdir: true}})
	if err := srv.Apply(cf); err != nil {
		t.Fatalf("%v\n%s", err, cf)
	}
	defer srv.Stop()
	client := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	get := func(path string) (int, string, string) {
		req, _ := http.NewRequest("GET", "http://127.0.0.1:18481"+path, nil)
		req.Host = "net.test"
		resp, err := client.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		b, _ := io.ReadAll(resp.Body)
		return resp.StatusCode, string(b), resp.Header.Get("Location")
	}
	for _, c := range []struct{ path, want string }{
		{"/es/wp-admin/", "admin /es/wp-admin/"},
		{"/es/wp-admin/options.php", "options"},
		{"/es/wp-login.php", "login /es/wp-login.php"},
		{"/es/wp-content/themes/a.css", "css"},
		{"/es/wp-includes/js/a.js", "js"},
		{"/es/some-page/", "index /es/some-page/"},
		{"/real/page.txt", "real"},
		{"/wp-admin/", "admin /wp-admin/"},
	} {
		code, body, _ := get(c.path)
		if code != 200 || body != c.want {
			t.Errorf("%s: %d %q, want %q", c.path, code, body, c.want)
		}
	}
	if code, _, loc := get("/es/wp-admin"); code != 301 || loc != "/es/wp-admin/" {
		t.Errorf("/es/wp-admin: %d -> %q", code, loc)
	}
}
