package pantheon

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// TestNetworkPullPush needs a MariaDB: FORGESITES_TEST_MARIADB=host:port:user:password.
func TestNetworkPullPush(t *testing.T) {
	spec := os.Getenv("FORGESITES_TEST_MARIADB")
	if spec == "" {
		t.Skip("FORGESITES_TEST_MARIADB not set")
	}
	f := strings.SplitN(spec, ":", 4)
	client, err := exec.LookPath("mariadb")
	if err != nil {
		t.Skip("no mariadb client")
	}
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "wp-config.php"), []byte("<?php\n$table_prefix = 'sr_';\ndefine('MULTISITE', true);\ndefine('SUBDOMAIN_INSTALL', true);\n"), 0o644)
	l := Local{Name: "sandridge", Dir: dir, WordPress: true, Domain: "sandridge.test", DB: "forgesites_ms_test",
		DBHost: f[0] + ":" + f[1], DBUser: f[2], DBPass: f[3], DBClient: client}
	args := dbArgs(f[0], f[1], f[2])
	setup := "DROP DATABASE IF EXISTS forgesites_ms_test; CREATE DATABASE forgesites_ms_test; USE forgesites_ms_test;" +
		"CREATE TABLE sr_site (id INT, domain VARCHAR(200)); INSERT INTO sr_site VALUES (1,'www.sandridge.com');" +
		"CREATE TABLE sr_blogs (blog_id INT, domain VARCHAR(200)); INSERT INTO sr_blogs VALUES (1,'www.sandridge.com'),(2,'es.sandridge.com'),(3,'brand.com');"
	if err := runDB(client, l.DBPass, nil, nil, append(args, "-e", setup)...); err != nil {
		t.Fatal(err)
	}
	defer runDB(client, l.DBPass, nil, nil, append(args, "-e", "DROP DATABASE forgesites_ms_test")...)
	var log bytes.Buffer
	pairs, err := pullNetwork(&log, l)
	if err != nil || len(pairs) != 3 {
		t.Fatalf("%v %v\n%s", pairs, err, log.String())
	}
	got := func() string {
		var out strings.Builder
		runDB(client, l.DBPass, nil, &out, append(args, "-N", "-B", "-e", "SELECT domain FROM sr_site; SELECT domain FROM sr_blogs ORDER BY blog_id", l.DB)...)
		return strings.Join(strings.Fields(out.String()), " ")
	}
	if g := got(); g != "sandridge.test sandridge.test es.sandridge.test brand.sandridge.test" {
		t.Fatalf("after pull: %s", g)
	}
	// Push the same database to "the environment" (here the same server).
	c := Conn{DBHost: f[0], DBPort: f[1], DBUser: f[2], DBPass: f[3], DB: l.DB}
	if _, err := pushNetwork(&log, l, c, "dev-sandridge.pantheonsite.io"); err != nil {
		t.Fatal(err)
	}
	if g := got(); g != "dev-sandridge.pantheonsite.io dev-sandridge.pantheonsite.io es.dev-sandridge.pantheonsite.io brand.dev-sandridge.pantheonsite.io" {
		t.Fatalf("after push: %s", g)
	}
	// Not a network: nothing happens.
	l.DB = "mysql"
	if p, err := pullNetwork(&log, l); p != nil || err != nil {
		t.Fatalf("plain site: %v %v", p, err)
	}
}
