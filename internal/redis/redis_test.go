package redis

import (
	"os"
	"os/exec"
	"testing"
	"time"

	"forgesites/internal/supervisor"
)

// TestServes runs the real redis-server when it is installed.
func TestServes(t *testing.T) {
	bin, err := Find()
	if err != nil {
		t.Skip("redis-server not installed")
	}
	root := t.TempDir()
	_ = os.MkdirAll(Dir(root), 0o700)
	_ = os.MkdirAll(root+"/logs", 0o700)
	port := 46379
	sup := supervisor.New()
	sup.Ensure(Spec(root, bin, port))
	defer sup.StopAll()
	deadline := time.Now().Add(10 * time.Second)
	for {
		if err = Ping(port, time.Second); err == nil {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("redis never answered: %v", err)
		}
		time.Sleep(100 * time.Millisecond)
	}
	if v := Version(bin); v == "" {
		t.Fatal("no version")
	}
	// The last database number a site can get must exist.
	if cli, err := exec.LookPath("redis-cli"); err == nil {
		out, err := exec.Command(cli, "-p", "46379", "-n", "255", "SET", "k", "v").CombinedOutput()
		if err != nil || string(out) != "OK\n" {
			t.Fatalf("db 255: %v %q", err, out)
		}
	}
}
