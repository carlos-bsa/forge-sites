package wpconfig

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// Pantheon's wp-config.php, trimmed.
const pantheon = `<?php
/**
 * Copy wp-config-local-sample.php to wp-config-local.php for local work.
 */
if ( file_exists( dirname( __FILE__ ) . '/wp-config-local.php' ) && ! isset( $_ENV['PANTHEON_ENVIRONMENT'] ) ) {
	require_once( dirname( __FILE__ ) . '/wp-config-local.php' );
} elseif ( file_exists( dirname( __FILE__ ) . '/wp-config-pantheon.php' ) && isset( $_ENV['PANTHEON_ENVIRONMENT'] ) ) {
	require_once( dirname( __FILE__ ) . '/wp-config-pantheon.php' );
}
`

func vals() Values {
	return Values{DBName: "acme", DBUser: "forgesites", DBPassword: "pw", DBHost: "127.0.0.1:3306",
		URL: "https://acme.test", SMTPPort: 1025, Secret: []byte("s")}
}

func TestLocalName(t *testing.T) {
	if n, ok := LocalName([]byte(pantheon)); !ok || n != "wp-config-local.php" {
		t.Fatalf("got %q %v", n, ok)
	}
	if _, ok := LocalName([]byte("<?php\ndefine('DB_NAME','x');\n")); ok {
		t.Fatal("plain wp-config has no local file")
	}
	if n, _ := LocalName([]byte("<?php\ninclude __DIR__ . \"/local-config.php\";\n")); n != "local-config.php" {
		t.Fatalf("got %q", n)
	}
}

func TestEnsure(t *testing.T) {
	dir := t.TempDir()
	if err := exec.Command("git", "init", "-q", dir).Run(); err != nil {
		t.Skip("no git")
	}
	os.WriteFile(filepath.Join(dir, "wp-config.php"), []byte(pantheon), 0o644)
	res, err := Ensure(dir, vals(), false)
	if err != nil || res.State != Written {
		t.Fatalf("%+v %v", res, err)
	}
	got, _ := os.ReadFile(filepath.Join(dir, "wp-config-local.php"))
	for _, want := range []string{"<?php", "define('DB_HOST', '127.0.0.1:3306')", "define('WP_HOME', 'https://acme.test')", "WPMS_SMTP_PORT', 1025"} {
		if !strings.Contains(string(got), want) {
			t.Errorf("missing %q in\n%s", want, got)
		}
	}
	// Kept out of git, wp-config.php untouched.
	if exec.Command("git", "-C", dir, "check-ignore", "-q", "wp-config-local.php").Run() != nil {
		t.Error("local file is not ignored")
	}
	if b, _ := os.ReadFile(filepath.Join(dir, "wp-config.php")); string(b) != pantheon {
		t.Error("wp-config.php changed")
	}
	// User lines below the block survive a rewrite; the block follows the new values.
	os.WriteFile(filepath.Join(dir, "wp-config-local.php"), append(got, []byte("define('WP_DEBUG', true);\n")...), 0o644)
	v := vals()
	v.DBHost = "127.0.0.1:3104"
	if _, err := Ensure(dir, v, false); err != nil {
		t.Fatal(err)
	}
	got, _ = os.ReadFile(filepath.Join(dir, "wp-config-local.php"))
	if !strings.Contains(string(got), "3104") || strings.Contains(string(got), "3306") || !strings.Contains(string(got), "WP_DEBUG") {
		t.Errorf("rewrite:\n%s", got)
	}
	ex, _ := os.ReadFile(filepath.Join(dir, ".git", "info", "exclude"))
	if strings.Count(string(ex), "/wp-config-local.php") != 1 {
		t.Errorf("exclude:\n%s", ex)
	}
}

func TestTheirs(t *testing.T) {
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "wp-config.php"), []byte(pantheon), 0o644)
	os.WriteFile(filepath.Join(dir, "wp-config-local.php"), []byte("<?php // mine\n"), 0o644)
	res, _ := Ensure(dir, vals(), false)
	if res.State != Theirs {
		t.Fatalf("%+v", res)
	}
	if b, _ := os.ReadFile(filepath.Join(dir, "wp-config-local.php")); string(b) != "<?php // mine\n" {
		t.Fatal("their file changed")
	}
	if res, _ = Ensure(dir, vals(), true); res.State != Written {
		t.Fatalf("%+v", res)
	}
	if b, _ := os.ReadFile(filepath.Join(dir, "wp-config-local.php.before-forgesites")); string(b) != "<?php // mine\n" {
		t.Fatal("no backup")
	}
}
