package pantheon

import (
	"bytes"
	"compress/gzip"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestStripDefiners(t *testing.T) {
	in := "CREATE TABLE t (a int);\n/*!50003 CREATE*/ /*!50017 DEFINER=`pantheon`@`%`*/ /*!50003 TRIGGER x BEFORE INSERT ON t FOR EACH ROW SET NEW.a=1 */;;\n" +
		"/*!50001 CREATE ALGORITHM=UNDEFINED */\n/*!50013 DEFINER=`root`@`localhost` SQL SECURITY DEFINER */\nINSERT INTO t VALUES (1);\n"
	out, _ := io.ReadAll(stripDefiners(strings.NewReader(in)))
	if strings.Contains(string(out), "DEFINER=") || !strings.Contains(string(out), "SQL SECURITY DEFINER") || !strings.Contains(string(out), "INSERT INTO t VALUES (1);") {
		t.Fatalf("%s", out)
	}
}

func TestHostOf(t *testing.T) {
	for in, want := range map[string]string{"https://sandridge.lndo.site": "sandridge.lndo.site", "http://a.com:8080/blog/": "a.com:8080", "": ""} {
		if got := hostOf(in); got != want {
			t.Errorf("hostOf(%q) = %q", in, got)
		}
	}
}

// TestImport needs a MariaDB where FORGESITES_TEST_IMPORT=host:port:user:pass can
// create imp_* databases (and no SUPER, to prove definers are dropped).
func TestImport(t *testing.T) {
	spec := os.Getenv("FORGESITES_TEST_IMPORT")
	if spec == "" {
		t.Skip("FORGESITES_TEST_IMPORT not set")
	}
	f := strings.SplitN(spec, ":", 4)
	client, err := exec.LookPath("mariadb")
	if err != nil {
		t.Skip("no mariadb client")
	}
	root := t.TempDir()
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "wp-config.php"), []byte("<?php\n$table_prefix = 'wp_';\n"), 0o644)
	l := Local{Name: "acme", Dir: dir, WordPress: true, Domain: "acme.test", DB: "imp_site",
		DBHost: f[0] + ":" + f[1], DBUser: f[2], DBPass: f[3], DBClient: client}
	args := dbArgs(f[0], f[1], f[2])
	sql := func(q string) string {
		var out bytes.Buffer
		if err := runDB(client, l.DBPass, nil, &out, append(args, "-N", "-e", q)...); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
		return strings.TrimSpace(out.String())
	}
	sql("DROP DATABASE IF EXISTS imp_site; DROP DATABASE IF EXISTS imp_src; CREATE DATABASE imp_site; CREATE DATABASE imp_src;" +
		"CREATE TABLE imp_site.old (a int);" +
		"CREATE TABLE imp_src.wp_options (option_name varchar(64), option_value text);" +
		"INSERT INTO imp_src.wp_options VALUES ('home','https://acme.lndo.site'),('siteurl','https://acme.lndo.site');")
	defer sql("DROP DATABASE IF EXISTS imp_site; DROP DATABASE IF EXISTS imp_src;")

	// From another server (here the same one).
	var log bytes.Buffer
	err = Import(&log, root, l, Source{Server: l.DBHost, User: f[2], Pass: f[3], DB: "imp_src"})
	if err != nil {
		t.Fatalf("%v\n%s", err, log.String())
	}
	if got := sql("SELECT option_value FROM imp_site.wp_options WHERE option_name='home'"); got != "https://acme.lndo.site" {
		t.Fatalf("home = %q", got) // wp-cli isn't here, so only the import is checked
	}
	if sql("SELECT COUNT(*) FROM information_schema.tables WHERE table_schema='imp_site' AND table_name='old'") != "0" {
		t.Fatal("old table survived")
	}
	if !strings.Contains(log.String(), "acme.lndo.site; moving it to acme.test") {
		t.Fatalf("no address move in the log:\n%s", log.String())
	}

	// From a gzipped file with a trigger owned by a user that isn't here.
	dump := "CREATE TABLE t (a int);\nDELIMITER ;;\n/*!50003 CREATE*/ /*!50017 DEFINER=`pantheon`@`%`*/ /*!50003 TRIGGER tr BEFORE INSERT ON t FOR EACH ROW SET NEW.a=NEW.a+1 */;;\nDELIMITER ;\nINSERT INTO t VALUES (1);\n"
	var gz bytes.Buffer
	zw := gzip.NewWriter(&gz)
	zw.Write([]byte(dump))
	zw.Close()
	file := filepath.Join(t.TempDir(), "dump.sql.gz")
	os.WriteFile(file, gz.Bytes(), 0o644)
	log.Reset()
	if err := Import(&log, root, l, Source{File: file}); err != nil {
		t.Fatalf("%v\n%s", err, log.String())
	}
	if got := sql("SELECT a FROM imp_site.t"); got != "2" {
		t.Fatalf("a = %q (trigger should have run)", got)
	}
	if !strings.Contains(log.String(), "Saving a snapshot") {
		t.Fatalf("no snapshot before replacing:\n%s", log.String())
	}
}
