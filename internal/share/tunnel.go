package share

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"sync"
	"time"
)

// Release is where cloudflared comes from. Tests point it elsewhere.
var Release = "https://github.com/cloudflare/cloudflared/releases/latest/download"

// Dir is where ForgeSites keeps cloudflared.
func Dir(root string) string { return filepath.Join(root, "cloudflared") }

// Find returns cloudflared: ForgeSites' copy, else one on PATH.
func Find(root string) (string, bool) {
	p := filepath.Join(Dir(root), "cloudflared")
	if st, err := os.Stat(p); err == nil && !st.IsDir() {
		return p, true
	}
	if p, err := exec.LookPath("cloudflared"); err == nil {
		return p, true
	}
	return "", false
}

// Install downloads the latest cloudflared (one static binary) into
// <root>/cloudflared.
func Install(client *http.Client, root string) (string, error) {
	arch := map[string]string{"amd64": "amd64", "arm64": "arm64"}[runtime.GOARCH]
	if arch == "" {
		return "", fmt.Errorf("no cloudflared build for %s", runtime.GOARCH)
	}
	resp, err := client.Get(Release + "/cloudflared-linux-" + arch)
	if err != nil {
		return "", fmt.Errorf("download cloudflared: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("download cloudflared: %s", resp.Status)
	}
	if err := os.MkdirAll(Dir(root), 0o755); err != nil {
		return "", err
	}
	dest := filepath.Join(Dir(root), "cloudflared")
	tmp := dest + ".new"
	out, err := os.OpenFile(tmp, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o755)
	if err != nil {
		return "", err
	}
	if _, err := io.Copy(out, resp.Body); err != nil {
		out.Close()
		os.Remove(tmp)
		return "", fmt.Errorf("download cloudflared: %w", err)
	}
	if err := out.Close(); err != nil {
		return "", err
	}
	return dest, os.Rename(tmp, dest)
}

// quickURL is the address cloudflared prints for a quick tunnel.
var quickURL = regexp.MustCompile(`https://[a-z0-9-]+\.trycloudflare\.com`)

// Tunnel is a running cloudflared quick tunnel.
type Tunnel struct {
	URL  string
	cmd  *exec.Cmd
	done chan struct{}
	mu   sync.Mutex
	tail []string // its last output lines, for errors
	err  error
}

// StartTunnel runs `cloudflared tunnel --url http://<local>` and waits until
// it prints its public address (or wait runs out). logFile gets its output.
func StartTunnel(bin, local, logFile string, wait time.Duration) (*Tunnel, error) {
	cmd := exec.Command(bin, "tunnel", "--no-autoupdate", "--url", "http://"+local)
	cmd.Env = append(os.Environ(), "HOME="+filepath.Dir(bin)) // no ~/.cloudflared config from root's home
	setDeathSignal(cmd)
	pr, pw := io.Pipe()
	cmd.Stdout, cmd.Stderr = pw, pw
	var log io.Writer = io.Discard
	closeLog := func() {}
	if f, err := os.OpenFile(logFile, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644); err == nil {
		log, closeLog = f, func() { f.Close() }
	}
	t := &Tunnel{cmd: cmd, done: make(chan struct{})}
	if err := cmd.Start(); err != nil {
		closeLog()
		return nil, err
	}
	scanned := make(chan struct{})
	found := make(chan string, 1)
	go func() {
		sc := bufio.NewScanner(pr)
		sent := false
		for sc.Scan() {
			line := sc.Text()
			fmt.Fprintln(log, line)
			t.mu.Lock()
			t.tail = append(t.tail, line)
			if len(t.tail) > 8 {
				t.tail = t.tail[1:]
			}
			t.mu.Unlock()
			if m := quickURL.FindString(line); m != "" && !sent && !strings.Contains(m, "api.trycloudflare") {
				found <- m
				sent = true
			}
		}
		close(scanned)
	}()
	go func() {
		err := cmd.Wait()
		t.mu.Lock()
		t.err = err
		t.mu.Unlock()
		pw.Close()
		<-scanned
		closeLog()
		close(t.done)
	}()
	select {
	case u := <-found:
		t.URL = u
		return t, nil
	case <-t.done:
		return nil, fmt.Errorf("Cloudflare's tunnel stopped before it gave an address:\n%s", t.lastLines())
	case <-time.After(wait):
		t.Stop()
		return nil, fmt.Errorf("Cloudflare didn't give an address within %s (is WSL online?):\n%s", wait, t.lastLines())
	}
}

func (t *Tunnel) lastLines() string {
	t.mu.Lock()
	defer t.mu.Unlock()
	return strings.Join(t.tail, "\n")
}

// Done closes when cloudflared exits.
func (t *Tunnel) Done() <-chan struct{} { return t.done }

// Stop ends the tunnel and waits for cloudflared to go.
func (t *Tunnel) Stop() {
	if t.cmd.Process == nil {
		return
	}
	_ = t.cmd.Process.Signal(os.Interrupt)
	select {
	case <-t.done:
	case <-time.After(5 * time.Second):
		_ = t.cmd.Process.Kill()
		<-t.done
	}
}

// ErrNotInstalled says cloudflared is missing.
var ErrNotInstalled = errors.New("cloudflared is not installed")
