package pantheon

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"forgesites/internal/php"
)

// fakeTerminus is a terminus.phar stand-in: PHP that answers from argv.
const fakeTerminus = `<?php
$a = array_slice($argv, 1);
file_put_contents(getenv('FAKE_LOG'), implode(' ', $a) . "\n", FILE_APPEND);
$cmd = $a[0] ?? '';
$state = getenv('FAKE_STATE');
switch ($cmd) {
case '--version': echo "Terminus 4.1.2\n"; break;
case 'auth:whoami':
  if (file_exists($state)) { echo "carlos@example.com\n"; } else { fwrite(STDERR, " [notice] You are not logged in.\n"); }
  break;
case 'auth:login': file_put_contents($state, 'x'); fwrite(STDERR, " [notice] Logging in via machine token.\n"); break;
case 'auth:logout': @unlink($state); break;
case 'site:list': echo json_encode(['u2' => ['name' => 'zeta', 'id' => 'u2', 'framework' => 'drupal'], 'u1' => ['name' => 'acme', 'id' => 'u1', 'framework' => 'wordpress']]); break;
case 'env:list': echo json_encode(['live' => ['id' => 'live'], 'feat1' => ['id' => 'feat1'], 'dev' => ['id' => 'dev'], 'test' => ['id' => 'test']]); break;
case 'domain:list': echo json_encode(['www.acme.com' => ['id' => 'www.acme.com', 'type' => 'custom'], 'live-acme.pantheonsite.io' => ['id' => 'live-acme.pantheonsite.io', 'type' => 'platform']]); break;
case 'backup:create': echo "Created a backup\n"; touch(getenv('FAKE_STATE') . '.backup'); break;
case 'backup:get':
  if (getenv('FAKE_NOBACKUP') && !file_exists(getenv('FAKE_STATE') . '.backup')) { fwrite(STDERR, " [error]  No backups available. Create one with terminus backup:create.\n"); exit(1); }
  $to = null;
  foreach ($a as $x) { if (strpos($x, '--to=') === 0) { $to = substr($x, 5); } }
  if ($to === null) { echo getenv('FAKE_URL') . "\n"; break; }
  file_put_contents($to, gzencode(getenv('FAKE_SQL')));
  break;
default: fwrite(STDERR, "[error] Command \"$cmd\" is not defined.\n"); exit(1);
}
`

// fakeWP logs wp-cli's arguments.
const fakeWP = `<?php file_put_contents(getenv('FAKE_WP'), implode(' ', array_slice($argv, 1)) . "\n", FILE_APPEND);`

func setup(t *testing.T) (root, log string) {
	t.Helper()
	sys, err := exec.LookPath("php")
	if err != nil {
		t.Skip("no php")
	}
	bin := t.TempDir()
	if err := os.Symlink(sys, filepath.Join(bin, "php8.3")); err != nil {
		t.Fatal(err)
	}
	old := php.BinDir
	php.BinDir = bin
	t.Cleanup(func() { php.BinDir = old })
	root = t.TempDir()
	for p, body := range map[string]string{Phar(root): fakeTerminus, WPCLI(root): fakeWP} {
		os.MkdirAll(filepath.Dir(p), 0o755)
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	log = filepath.Join(root, "log")
	t.Setenv("FAKE_LOG", log)
	t.Setenv("FAKE_STATE", filepath.Join(root, "loggedin"))
	t.Setenv("FAKE_WP", filepath.Join(root, "wp.log"))
	return root, log
}

func TestTerminus(t *testing.T) {
	root, log := setup(t)
	if v, err := Version(root); err != nil || v != "4.1.2" {
		t.Fatalf("Version = %q, %v", v, err)
	}
	if e, err := WhoAmI(root); err != nil || e != "" {
		t.Fatalf("WhoAmI logged out = %q, %v", e, err)
	}
	if _, err := Login(root, "bad token!"); err == nil {
		t.Fatal("accepted a bad token")
	}
	if e, err := Login(root, "abcdefghijklmnopqrstuvwxyz0123456789ABCD"); err != nil || e != "carlos@example.com" {
		t.Fatalf("Login = %q, %v", e, err)
	}
	sites, err := Sites(root)
	if err != nil || len(sites) != 2 || sites[0].Name != "acme" || sites[1].Framework != "drupal" {
		t.Fatalf("Sites = %+v, %v", sites, err)
	}
	envs, err := Envs(root, "acme")
	if err != nil || !reflect.DeepEqual(envs, []string{"dev", "test", "live", "feat1"}) {
		t.Fatalf("Envs = %v, %v", envs, err)
	}
	d, err := Domains(root, "acme.live")
	if err != nil || !reflect.DeepEqual(d, []string{"live-acme.pantheonsite.io", "www.acme.com"}) {
		t.Fatalf("Domains = %v, %v", d, err)
	}
	if _, err := Output(root, "nope"); err == nil || !strings.Contains(err.Error(), "is not defined") {
		t.Fatalf("error = %v", err)
	}
	st := GetStatus(root)
	if !st.Installed || !st.LoggedIn || st.Version != "4.1.2" || st.PHP != "8.3" {
		t.Fatalf("status = %+v", st)
	}
	// Logged out with a saved token: status logs back in by itself.
	tokens := t.TempDir()
	t.Setenv("TERMINUS_TOKENS_DIR", tokens)
	os.WriteFile(filepath.Join(tokens, "carlos@example.com"), []byte("{}"), 0o600)
	os.Remove(filepath.Join(root, "loggedin"))
	if st := GetStatus(root); !st.LoggedIn || len(st.Saved) != 1 {
		t.Fatalf("no automatic login: %+v", st)
	}
	if err := Logout(root); err != nil {
		t.Fatal(err)
	}
	data, _ := os.ReadFile(log)
	if !strings.Contains(string(data), "site:list --format=json --fields=name,id,framework --no-interaction --no-ansi") {
		t.Fatalf("log:\n%s", data)
	}
	if !strings.Contains(string(data), "auth:login --machine-token=abcdefghijklmnopqrstuvwxyz0123456789ABCD") {
		t.Fatalf("login not passed as --machine-token:\n%s", data)
	}
}

func TestQuiet(t *testing.T) {
	got := quiet([]string{"remote:wp", "a.dev", "--", "plugin", "list"})
	want := []string{"remote:wp", "a.dev", "--no-interaction", "--no-ansi", "--", "plugin", "list"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("quiet = %v", got)
	}
}

func TestPushRefusesLive(t *testing.T) {
	err := Push(&bytes.Buffer{}, t.TempDir(), Local{}, Options{Site: "acme", Env: "live", DB: true})
	if err == nil || !strings.Contains(err.Error(), "never pushes to live") {
		t.Fatalf("err = %v", err)
	}
}

// TestPullDB needs a MariaDB login: FORGESITES_TEST_DB=user:password@127.0.0.1:3306
func TestPullDB(t *testing.T) {
	dsn := os.Getenv("FORGESITES_TEST_DB")
	if dsn == "" {
		t.Skip("FORGESITES_TEST_DB not set")
	}
	root, log := setup(t)
	up, host, _ := strings.Cut(dsn, "@")
	user, pass, _ := strings.Cut(up, ":")
	client, _ := exec.LookPath("mariadb")
	t.Setenv("FAKE_SQL", "CREATE TABLE wp_options (option_name varchar(64), option_value text); INSERT INTO wp_options VALUES ('home','https://www.acme.com');")
	os.WriteFile(filepath.Join(root, "loggedin"), []byte("x"), 0o600)
	dir := t.TempDir()
	l := Local{Name: "acme", Dir: dir, WordPress: true, Domain: "acme.test", DB: "forgesites_pull_test",
		DBHost: host, DBUser: user, DBPass: pass, DBClient: client, PHP: "php"}
	var out bytes.Buffer
	t.Setenv("FAKE_NOBACKUP", "1")
	if err := Pull(&out, root, l, Options{Site: "acme", Env: "live", DB: true, Backup: false}); err != nil {
		t.Fatalf("%v\n%s", err, out.String())
	}
	var got bytes.Buffer
	if err := runDB(client, pass, nil, &got, append(dbArgs("127.0.0.1", strings.Split(host, ":")[1], user), "-N", "-e", "SELECT option_value FROM forgesites_pull_test.wp_options")...); err != nil {
		t.Fatal(err)
	}
	if strings.TrimSpace(got.String()) != "https://www.acme.com" {
		t.Fatalf("imported %q", got.String())
	}
	wp, _ := os.ReadFile(filepath.Join(root, "wp.log"))
	for _, want := range []string{"search-replace //live-acme.pantheonsite.io //acme.test", "search-replace //www.acme.com //acme.test", "search-replace https://acme.test http://acme.test"} {
		if !strings.Contains(string(wp), want) {
			t.Fatalf("wp-cli calls:\n%s\nmissing %q", wp, want)
		}
	}
	tl, _ := os.ReadFile(log)
	if !strings.Contains(string(tl), "backup:create acme.live --element=db") || !strings.Contains(out.String(), "no database backup yet") {
		t.Fatalf("terminus log:\n%s", tl)
	}
	_ = runDB(client, pass, nil, nil, append(dbArgs("127.0.0.1", strings.Split(host, ":")[1], user), "-e", "DROP DATABASE forgesites_pull_test")...)
}

// TestUsersTerminus uses a Terminus the user installed before ForgeSites.
func TestUsersTerminus(t *testing.T) {
	root, _ := setup(t)
	sys, _ := exec.LookPath("php")
	own := filepath.Join(t.TempDir(), "terminus")
	body, _ := os.ReadFile(Phar(root))
	if err := os.WriteFile(own, append([]byte("#!"+sys+"\n"), body...), 0o755); err != nil {
		t.Fatal(err)
	}
	os.Remove(Phar(root))
	UserTools = []string{own}
	t.Cleanup(func() { UserTools = nil })
	if !Installed(root) || Own(root) || Path(root) != own {
		t.Fatalf("Installed %v Own %v Path %q", Installed(root), Own(root), Path(root))
	}
	if v, err := Version(root); err != nil || v != "4.1.2" {
		t.Fatalf("Version = %q, %v", v, err)
	}
	// A ForgeSites wrapper is never taken for the user's Terminus.
	os.WriteFile(own, []byte("#!/bin/sh\n# Added by SiteMan\nexec forgesites terminus \"$@\"\n"), 0o755)
	if p := findTool("terminus", nil); p == own {
		t.Fatal("took ForgeSites' wrapper")
	}
}
