package project

import (
	"os"
	"path/filepath"
	"testing"
)

func write(t *testing.T, path, body string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestPantheonWordPress(t *testing.T) {
	dir := t.TempDir()
	write(t, filepath.Join(dir, "pantheon.upstream.yml"), "api_version: 1\nphp_version: 8.1\n")
	write(t, filepath.Join(dir, "pantheon.yml"), "api_version: 1\nweb_docroot: true\nphp_version: '8.2' # pinned\ndatabase:\n  version: 10.6\n")
	write(t, filepath.Join(dir, "web", "index.php"), "<?php")
	write(t, filepath.Join(dir, "web", "wp-config.php"), "<?php")
	write(t, filepath.Join(dir, ".nvmrc"), "v20.11.0\n")

	info := Inspect(dir)
	if info.Kind != WordPress || info.Host != Pantheon || info.Docroot != "web" {
		t.Fatalf("got %+v", info)
	}
	if info.PHP != "8.2" || info.PHPSource != "pantheon.yml" {
		t.Errorf("php = %q from %q", info.PHP, info.PHPSource)
	}
	if info.MariaDB != "10.6" {
		t.Errorf("mariadb = %q", info.MariaDB)
	}
	if info.Node != "20" || info.NodeSource != ".nvmrc" {
		t.Errorf("node = %q from %q", info.Node, info.NodeSource)
	}
}

func TestScanSkipsNonProjects(t *testing.T) {
	root := t.TempDir()
	write(t, filepath.Join(root, "blog", "wp-load.php"), "<?php")
	write(t, filepath.Join(root, "notes", "readme.txt"), "x")
	write(t, filepath.Join(root, ".hidden", "index.php"), "<?php")
	got := Scan([]string{root})
	if len(got) != 1 || filepath.Base(got[0].Path) != "blog" {
		t.Fatalf("got %+v", got)
	}
}
