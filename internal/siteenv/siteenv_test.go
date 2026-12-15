package siteenv

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestVars(t *testing.T) {
	base := Values{Site: "acme", DBName: "acme", DBUser: "forgesites", DBPassword: "p'w", DBHost: "127.0.0.1:3306",
		URL: "https://acme.test", SMTPPort: 1025, Secret: []byte("s")}
	m := Vars(base)
	if m["FORGESITES"] != "1" || m["FORGESITES_DB_HOST"] != "127.0.0.1:3306" || m["FORGESITES_URL"] != "https://acme.test" {
		t.Fatalf("%v", m)
	}
	if _, ok := m["PANTHEON_ENVIRONMENT"]; ok {
		t.Fatal("Pantheon variables only when switched on")
	}
	base.Pantheon, base.PantheonID = true, "acme-site"
	m = Vars(base)
	if m["PANTHEON_ENVIRONMENT"] != "lando" || m["DB_HOST"] != "127.0.0.1" || m["DB_PORT"] != "3306" ||
		m["PANTHEON_SITE_NAME"] != "acme-site" || len(m["AUTH_KEY"]) < 20 || m["AUTH_KEY"] == m["NONCE_SALT"] {
		t.Fatalf("%v", m)
	}
}

// With PHP installed, the file must set $_ENV and getenv() as Pantheon's
// wp-config and a site's own local file read them.
func TestPHPFile(t *testing.T) {
	phpBin, err := exec.LookPath("php")
	if err != nil {
		t.Skip("no php")
	}
	f := filepath.Join(t.TempDir(), "env", "acme.php")
	vars := Vars(Values{Site: "acme", DBName: "acme", DBUser: "u", DBPassword: `it's\\"x`, DBHost: "127.0.0.1:3104",
		URL: "https://acme.test", Pantheon: true, Secret: []byte("s")})
	if err := Write(f, "acme", vars); err != nil {
		t.Fatal(err)
	}
	if st, _ := os.Stat(f); os.Geteuid() != 0 && st.Mode().Perm() != 0o600 {
		t.Fatalf("mode %v", st.Mode())
	}
	script := filepath.Join(t.TempDir(), "show.php") // auto_prepend_file skips php -r
	_ = os.WriteFile(script, []byte(`<?php echo $_ENV['DB_PASSWORD'], '|', getenv('FORGESITES_DB_HOST'), '|', $_ENV['PANTHEON_ENVIRONMENT'], '|', $_SERVER['DB_PORT'];`), 0o644)
	out, err := exec.Command(phpBin, "-d", "auto_prepend_file="+f, script).CombinedOutput()
	if err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	if want := `it's\\"x|127.0.0.1:3104|lando|3104`; strings.TrimSpace(string(out)) != want {
		t.Fatalf("got %s, want %s", out, want)
	}
}

func TestVarsKeepSiteManNames(t *testing.T) {
	v := Vars(Values{Site: "acme", URL: "https://acme.test", DBName: "acme", DBHost: "127.0.0.1:3306"})
	if v["SITEMAN"] != "1" || v["SITEMAN_DB_NAME"] != "acme" || v["FORGESITES_URL"] != v["SITEMAN_URL"] {
		t.Fatalf("%v", v)
	}
}
