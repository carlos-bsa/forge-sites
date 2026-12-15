package jobs

import (
	"errors"
	"os/exec"
	"strings"
	"testing"
	"time"
)

func wait(t *testing.T, m *Manager, id string) Job {
	t.Helper()
	for range 200 {
		j, _, _, err := m.Get(id, 0)
		if err != nil {
			t.Fatal(err)
		}
		if j.State != Running {
			return j
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("job never finished")
	return Job{}
}

func TestJobRunsLogsAndReloads(t *testing.T) {
	dir := t.TempDir()
	m, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	j, err := m.Start("acme", "pull", "Pull from acme.live", exec.Command("sh", "-c", "echo one; echo two; sleep 0.2"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := m.Start("acme", "push", "Push", exec.Command("true")); !errors.Is(err, ErrBusy) {
		t.Fatalf("second job for the same site: %v, want ErrBusy", err)
	}
	if got := wait(t, m, j.ID); got.State != Done {
		t.Fatalf("state %q", got.State)
	}
	_, log, next, _ := m.Get(j.ID, 0)
	if log != "one\ntwo\n" || next != int64(len(log)) {
		t.Fatalf("log %q next %d", log, next)
	}
	if _, rest, _, _ := m.Get(j.ID, 4); rest != "two\n" {
		t.Fatalf("from offset: %q", rest)
	}

	m2, _ := Open(dir)
	if l := m2.List(); len(l) != 1 || l[0].State != Done || l[0].Title != "Pull from acme.live" {
		t.Fatalf("reloaded %+v", l)
	}
}

func TestFailedJobKeepsLastLine(t *testing.T) {
	m, _ := Open(t.TempDir())
	j, _ := m.Start("acme", "pull", "Pull", exec.Command("sh", "-c", "echo working; echo 'forgesites: no backup found' >&2; exit 1"))
	got := wait(t, m, j.ID)
	if got.State != Failed || got.Error != "no backup found" {
		t.Fatalf("%+v", got)
	}
}

func TestInterruptedAndPrune(t *testing.T) {
	dir := t.TempDir()
	m, _ := Open(dir)
	m.mu.Lock()
	running := &Job{ID: "x", Site: "acme", State: Running, Started: time.Now()}
	m.jobs["x"] = running
	m.save(running)
	m.mu.Unlock()
	m2, _ := Open(dir)
	if l := m2.List(); l[0].State != Interrupted {
		t.Fatalf("%+v", l)
	}
	for i := range Keep + 2 {
		j, err := m2.Start("acme", "pull", "Pull", exec.Command("true"))
		if err != nil {
			t.Fatal(i, err)
		}
		wait(t, m2, j.ID)
	}
	n := 0
	for _, j := range m2.List() {
		if strings.HasPrefix(j.ID, "2") || j.ID == "x" {
			n++
		}
	}
	if n > Keep+1 { // the newest started one is pruned only on the next start
		t.Fatalf("%d jobs kept", n)
	}
}
