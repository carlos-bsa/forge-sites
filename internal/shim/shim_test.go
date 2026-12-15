package shim

import (
	"os"
	"path/filepath"
	"testing"

	"forgesites/internal/config"
	"forgesites/internal/paths"
	"forgesites/internal/php"
)

func TestResolve(t *testing.T) {
	tmp := t.TempDir()
	bin := filepath.Join(tmp, "bin")
	os.MkdirAll(bin, 0o755)
	for _, v := range []string{"8.2", "8.3"} {
		os.WriteFile(filepath.Join(bin, "php"+v), []byte("#!/bin/sh\n"), 0o755)
	}
	php.BinDir = bin
	root := filepath.Join(tmp, "home")
	sites := filepath.Join(tmp, "www")
	os.MkdirAll(filepath.Join(sites, "acme", "web", "wp-content"), 0o755)
	os.WriteFile(filepath.Join(sites, "acme", "pantheon.yml"), []byte("php_version: 8.2\n"), 0o644)
	os.MkdirAll(filepath.Join(sites, "plain"), 0o755)
	other := filepath.Join(tmp, "elsewhere", "shop", "src")
	os.MkdirAll(other, 0o755)
	os.WriteFile(filepath.Join(tmp, "elsewhere", "shop", ".forgesites"), []byte("php: 8.2\n"), 0o644)

	os.MkdirAll(root, 0o700)
	store, _ := config.Open(paths.Config(root))
	store.Update(func(c *config.Config) error {
		c.ScanFolders = []string{sites}
		c.DefaultPHP = "8.3"
		return nil
	})

	cases := []struct{ dir, want, source string }{
		{filepath.Join(sites, "acme", "web", "wp-content"), "8.2", "pantheon.yml"},
		{filepath.Join(sites, "plain"), "8.3", "default"},
		{tmp, "8.3", "default"},
	}
	for _, c := range cases {
		got, b := Resolve(root, c.dir)
		if got.Version != c.want || got.Source != c.source || b != filepath.Join(bin, "php"+c.want) {
			t.Errorf("%s: got %+v %s, want %s from %s", c.dir, got, b, c.want, c.source)
		}
	}
	t.Setenv("FORGESITES_PHP", "8.2")
	if got, _ := Resolve(root, filepath.Join(sites, "plain")); got.Version != "8.2" {
		t.Errorf("FORGESITES_PHP ignored: %+v", got)
	}
}
