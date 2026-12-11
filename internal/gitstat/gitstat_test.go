package gitstat

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestParse(t *testing.T) {
	out := "# branch.oid 1234567890abcdef\n# branch.head feature/x\n# branch.upstream origin/feature/x\n# branch.ab +2 -1\n" +
		"1 .M N... 100644 100644 100644 a b wp-content/a.php\n? new.txt\nu UU N... 1 2 3 4 a b c conflict.php\n"
	s := Parse([]byte(out))
	if s.Branch != "feature/x" || s.Commit != "1234567" || s.Upstream != "origin/feature/x" || s.Ahead != 2 || s.Behind != 1 || s.Changed != 3 {
		t.Fatalf("%+v", s)
	}
	d := Parse([]byte("# branch.oid abcdef1234\n# branch.head (detached)\n"))
	if !d.Detached || d.Branch != "" || d.Changed != 0 {
		t.Fatalf("%+v", d)
	}
}

func TestReadAndNewBranch(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("no git")
	}
	dir := t.TempDir()
	git := func(args ...string) {
		c := exec.Command("git", append([]string{"-C", dir, "-c", "user.name=t", "-c", "user.email=t@t"}, args...)...)
		if out, err := c.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	if s, _ := Read(dir); s != nil {
		t.Fatal("not a repo yet, want nil")
	}
	git("init", "-q", "-b", "main")
	os.WriteFile(filepath.Join(dir, "a.txt"), []byte("a"), 0o644)
	git("add", ".")
	git("commit", "-qm", "first")
	os.WriteFile(filepath.Join(dir, "a.txt"), []byte("b"), 0o644)
	os.WriteFile(filepath.Join(dir, "b.txt"), []byte("b"), 0o644)

	s, err := Read(dir)
	if err != nil || s.Branch != "main" || s.Changed != 2 || s.Upstream != "" {
		t.Fatalf("%+v %v", s, err)
	}
	if err := NewBranch(dir, "bad name", ""); err == nil {
		t.Fatal("want invalid name error")
	}
	if err := NewBranch(dir, "main", ""); err == nil {
		t.Fatal("want exists error")
	}
	if err := NewBranch(dir, "feature/x", ""); err != nil {
		t.Fatal(err)
	}
	s, _ = Read(dir)
	if s.Branch != "feature/x" || s.Changed != 2 {
		t.Fatalf("changes should come along: %+v", s)
	}
	var c Cache
	c.TTL = 1e9
	got := c.Get([]string{dir, t.TempDir()})
	if got[0] == nil || got[0].Branch != "feature/x" || got[1] != nil {
		t.Fatalf("%+v", got)
	}
}

func TestBranchesSwitchFetch(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("no git")
	}
	remote, dir := t.TempDir(), t.TempDir()
	git := func(d string, args ...string) {
		c := exec.Command("git", append([]string{"-C", d, "-c", "user.name=t", "-c", "user.email=t@t"}, args...)...)
		if out, err := c.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	git(remote, "init", "-q", "-b", "main")
	os.WriteFile(filepath.Join(remote, "a.txt"), []byte("a"), 0o644)
	git(remote, "add", ".")
	git(remote, "commit", "-qm", "first")
	git(remote, "branch", "develop")
	git(dir, "clone", "-q", remote, ".")

	b, err := Branches(dir)
	if err != nil || b.Current != "main" || len(b.Local) != 1 || !contains(b.Remote, "origin/develop") || contains(b.Remote, "origin/HEAD") {
		t.Fatalf("%+v %v", b, err)
	}
	// A branch added on the remote shows after Fetch.
	git(remote, "branch", "release")
	if err := Fetch(dir); err != nil {
		t.Fatal(err)
	}
	if b, _ = Branches(dir); !contains(b.Remote, "origin/release") {
		t.Fatalf("after fetch: %+v", b)
	}
	// Switching to a remote branch creates the local one, tracking it.
	if err := Switch(dir, "origin/develop"); err != nil {
		t.Fatal(err)
	}
	if s, _ := Read(dir); s.Branch != "develop" || s.Upstream != "origin/develop" {
		t.Fatalf("%+v", s)
	}
	if err := Switch(dir, "main"); err != nil {
		t.Fatal(err)
	}
	// New branch from a chosen base, not tracking it.
	if err := NewBranch(dir, "feature/y", "origin/release"); err != nil {
		t.Fatal(err)
	}
	if s, _ := Read(dir); s.Branch != "feature/y" || s.Upstream != "" {
		t.Fatalf("%+v", s)
	}
	if err := NewBranch(dir, "z", "nope"); err == nil {
		t.Fatal("want unknown base error")
	}
	// A change that clashes with the other branch: git refuses, nicely.
	git(dir, "switch", "-q", "main")
	os.WriteFile(filepath.Join(dir, "a.txt"), []byte("main2"), 0o644)
	git(dir, "commit", "-qam", "main2")
	os.WriteFile(filepath.Join(dir, "a.txt"), []byte("dirty"), 0o644)
	err = Switch(dir, "develop")
	if err == nil || !strings.Contains(err.Error(), "clash") || !strings.Contains(err.Error(), "a.txt") {
		t.Fatalf("want clash error, got %v", err)
	}
}

func contains(list []string, s string) bool {
	for _, v := range list {
		if v == s {
			return true
		}
	}
	return false
}
