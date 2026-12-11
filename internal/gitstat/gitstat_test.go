package gitstat

import (
	"os"
	"os/exec"
	"path/filepath"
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
	if err := NewBranch(dir, "bad name"); err == nil {
		t.Fatal("want invalid name error")
	}
	if err := NewBranch(dir, "main"); err == nil {
		t.Fatal("want exists error")
	}
	if err := NewBranch(dir, "feature/x"); err != nil {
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
