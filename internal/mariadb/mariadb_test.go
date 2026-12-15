package mariadb

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"forgesites/internal/paths"
)

func fakeTarball(t *testing.T, top string) []byte {
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gz)
	for _, f := range []string{"bin/mariadbd", "scripts/mariadb-install-db", "bin/mariadb", "bin/mariadb-admin"} {
		body := []byte("#!/bin/sh\n")
		tw.WriteHeader(&tar.Header{Name: top + "/" + f, Mode: 0o755, Size: int64(len(body)), Typeflag: tar.TypeReg})
		tw.Write(body)
	}
	tw.WriteHeader(&tar.Header{Name: "../evil", Mode: 0o644, Typeflag: tar.TypeReg})
	tw.Close()
	gz.Close()
	return buf.Bytes()
}

func TestInstallRejectsEscapingPaths(t *testing.T) {
	data := fakeTarball(t, "mariadb-10.6.21-linux-systemd-x86_64")
	if err := untar(bytes.NewReader(data), t.TempDir()); err == nil {
		t.Fatal("archive with ../ path was accepted")
	}
}

func TestInstallFromFakeMirror(t *testing.T) {
	arch := map[string]string{"amd64": "x86_64", "arm64": "aarch64"}[runtime.GOARCH]
	top := "mariadb-10.6.21-linux-systemd-" + arch
	// Without the evil entry.
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gz)
	for _, f := range []string{"bin/mariadbd", "scripts/mariadb-install-db", "bin/mariadb"} {
		tw.WriteHeader(&tar.Header{Name: top + "/" + f, Mode: 0o755, Size: 2, Typeflag: tar.TypeReg})
		tw.Write([]byte("x\n"))
	}
	tw.Close()
	gz.Close()
	data := buf.Bytes()
	sum := sha256.Sum256(data)

	var srv *httptest.Server
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/10.6/":
			fmt.Fprintf(w, `{"releases":{"10.6.9":{"files":[]},"10.6.21":{"files":[
				{"file_name":"%s.tar.gz","file_download_url":"%s/dl","checksum":{"sha256sum":"%s"}},
				{"file_name":"mariadb-10.6.21.tar.gz","file_download_url":"%s/src","checksum":{}}]}}}`,
				top, srv.URL, hex.EncodeToString(sum[:]), srv.URL)
		case "/dl":
			w.Write(data)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	API = srv.URL
	root := t.TempDir()
	if err := Install(srv.Client(), root, "10.6", nil); err != nil {
		t.Fatal(err)
	}
	r, ok := fromDir(paths.MariaDB(root, "10.6"), "10.6")
	if !ok || !strings.HasSuffix(r.Install, "scripts/mariadb-install-db") {
		t.Fatalf("release not usable: %+v", r)
	}
	if got := Installed(root); len(got) != 1 || got[0] != "10.6" {
		t.Fatalf("Installed = %v", got)
	}
}

func TestDefaultDBName(t *testing.T) {
	if got := DefaultDBName("my-site"); got != "my_site" || !ValidDBName(got) {
		t.Fatal(got)
	}
	if ValidDBName("a`b") {
		t.Fatal("backtick accepted")
	}
}

// TestSystemServer runs the apt MariaDB end to end when one is installed.
func TestSystemServer(t *testing.T) {
	if _, err := os.Stat(filepath.Join(SystemBase, "sbin/mariadbd")); err != nil {
		t.Skip("no system MariaDB")
	}
	version := serverVersion(filepath.Join(SystemBase, "sbin/mariadbd"))
	root, err := os.MkdirTemp("/tmp", "smdb-") // short path: socket names are limited
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(root)
	spec, err := Prepare(root, version, 33306)
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(spec.Path, spec.Args...)
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() { cmd.Process.Kill(); cmd.Wait() }()
	r, _ := Find(root, version)
	c := NewClient(root, r)
	if err := c.WaitReady(30 * time.Second); err != nil {
		log, _ := os.ReadFile(LogFile(root, version))
		t.Fatalf("%v\n%s", err, log)
	}
	ctx := context.Background()
	login, err := EnsureLogin(root)
	if err != nil {
		t.Fatal(err)
	}
	if err := c.Bootstrap(ctx, login); err != nil {
		t.Fatal(err)
	}
	if err := c.EnsureDatabase(ctx, "my_site"); err != nil {
		t.Fatal(err)
	}
	dbs, _ := c.Databases(ctx)
	if strings.Join(dbs, ",") != "my_site" {
		t.Fatalf("databases = %v", dbs)
	}
	// TCP as root without a password, the way WordPress connects.
	out, err := exec.Command(r.Client, "--no-defaults", "-h", "127.0.0.1", "-P", "33306", "-uroot", "-e", "SELECT CURRENT_USER()").CombinedOutput()
	if err != nil || !strings.Contains(string(out), "root@") {
		t.Fatalf("tcp login: %v %s", err, out)
	}
	// The ForgeSites login, as wp-config-local.php uses it.
	out, err = exec.Command(r.Client, "--no-defaults", "-h", "127.0.0.1", "-P", "33306", "-u"+login.User, "-p"+login.Password,
		"-e", "SELECT CURRENT_USER()").CombinedOutput()
	if err != nil || !strings.Contains(string(out), "forgesites@") {
		t.Fatalf("forgesites login: %v %s", err, out)
	}
	// Seen as a system server: ForgeSites logs in with its own user and finds the port.
	old := SystemSockets
	SystemSockets = []string{Socket(root, version)}
	defer func() { SystemSockets = old }()
	if port, err := SystemClient(login).ServerPort(ctx); err != nil || port != 33306 {
		t.Fatalf("system port = %d, %v", port, err)
	}
	if err := SystemClient(login).EnsureDatabase(ctx, "other"); err != nil {
		t.Fatal(err)
	}
}

func TestPort(t *testing.T) {
	for v, want := range map[string]int{"10.6": 3306, "10.4": 3104, "10.11": 3111, "11.4": 3204, "x": 0} {
		if got := Port(v, "10.6", 3306); got != want {
			t.Errorf("Port(%s) = %d, want %d", v, got, want)
		}
	}
}

func TestMissingLibs(t *testing.T) {
	ldd := []byte("\tlinux-vdso.so.1 (0x00007ffc)\n\tlibaio.so.1 => not found\n\tlibz.so.1 => /lib/x86_64-linux-gnu/libz.so.1 (0x1)\n\tlibncurses.so.5 => not found\n")
	if got := strings.Join(missingLibs(ldd), ","); got != "libaio.so.1,libncurses.so.5" {
		t.Fatal(got)
	}
}

func TestPasswordSQL(t *testing.T) {
	sql, err := PasswordSQL(Login{User: "forgesites", Password: "easy_1"})
	if err != nil || !strings.Contains(sql, "ALTER USER IF EXISTS 'forgesites'@'127.0.0.1' IDENTIFIED BY 'easy_1';") || strings.Contains(sql, "GRANT") {
		t.Fatalf("%q %v", sql, err)
	}
	for _, bad := range []string{"", "a b", "x';DROP", strings.Repeat("a", 33)} {
		if _, err := PasswordSQL(Login{User: "forgesites", Password: bad}); err == nil {
			t.Errorf("%q accepted", bad)
		}
	}
}
