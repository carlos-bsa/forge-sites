package gitclone

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestParse(t *testing.T) {
	for in, want := range map[string][2]string{
		"git@bitbucket.org:bsa/acme-site.git":            {"git@bitbucket.org:bsa/acme-site.git", "https://bitbucket.org/bsa/acme-site.git"},
		"https://carlos@bitbucket.org/bsa/acme-site.git": {"git@bitbucket.org:bsa/acme-site.git", "https://carlos@bitbucket.org/bsa/acme-site.git"},
		"https://github.com/acme/site":                   {"git@github.com:acme/site.git", "https://github.com/acme/site.git"},
		"ssh://git@bitbucket.org/bsa/acme.git":           {"git@bitbucket.org:bsa/acme.git", "https://bitbucket.org/bsa/acme.git"},
		"git clone git@bitbucket.org:bsa/acme.git":       {"git@bitbucket.org:bsa/acme.git", "https://bitbucket.org/bsa/acme.git"},
	} {
		r, err := Parse(in)
		if err != nil {
			t.Errorf("%s: %v", in, err)
			continue
		}
		if r.SSH() != want[0] || r.HTTPS() != want[1] {
			t.Errorf("%s: ssh %s https %s", in, r.SSH(), r.HTTPS())
		}
	}
	for _, bad := range []string{"", "acme", "-oProxyCommand=x", "file:///etc", "https://host/-x/y", "git@host:a b/c", "ext::sh -c x"} {
		if _, err := Parse(bad); err == nil {
			t.Errorf("%q accepted", bad)
		}
	}
	if r, _ := Parse("git@bitbucket.org:bsa/acme-site.git"); r.Name() != "acme-site" {
		t.Errorf("name %s", r.Name())
	}
}

func TestClone(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("no git")
	}
	src := t.TempDir()
	run := func(dir string, args ...string) {
		c := exec.Command("git", args...)
		c.Dir = dir
		c.Env = append(os.Environ(), "GIT_AUTHOR_NAME=t", "GIT_AUTHOR_EMAIL=t@t", "GIT_COMMITTER_NAME=t", "GIT_COMMITTER_EMAIL=t@t")
		if out, err := c.CombinedOutput(); err != nil {
			t.Fatalf("%v: %s", err, out)
		}
	}
	run(src, "init", "-q")
	os.WriteFile(filepath.Join(src, "index.php"), []byte("<?php"), 0o644)
	run(src, "add", ".")
	run(src, "commit", "-qm", "x")
	dest := filepath.Join(t.TempDir(), "sites", "acme")
	var out strings.Builder
	if err := Clone(src, dest, &out); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dest, "index.php")); err != nil {
		t.Fatal("not cloned")
	}
	if err := Clone(src, dest, &out); err == nil || !strings.Contains(err.Error(), "isn't empty") {
		t.Fatalf("must refuse a full folder: %v", err)
	}
	missing := filepath.Join(t.TempDir(), "x")
	if err := Clone("https://127.0.0.1:1/none/repo.git", missing, &out); err == nil {
		t.Fatal("bad clone succeeded")
	}
	if _, err := os.Stat(missing); err == nil {
		t.Fatal("half-made folder left")
	}
}
