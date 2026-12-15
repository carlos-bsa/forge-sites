// Package redis runs one Redis server for every site, when switched on.
//
// Redis comes from Ubuntu (apt install redis-server, done as root by
// `forgesites redis install`), whose own redis-server service is disabled so
// it doesn't hold the port: ForgeSites' daemon runs redis-server itself, on
// 127.0.0.1, with its data in <root>/redis. Each site gets its own database
// number and key prefix (see config.RedisDB), so a "flush cache" in one site
// leaves the others alone.
package redis

import (
	"bufio"
	"errors"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"

	"forgesites/internal/paths"
	"forgesites/internal/supervisor"
)

// Databases is how many database numbers the server has: one per site.
const Databases = 256

// SpecName is Redis's supervisor name.
const SpecName = "redis"

// Dir is where Redis keeps its data (dump.rdb).
func Dir(root string) string { return filepath.Join(root, "redis") }

// Bins are where redis-server is looked for besides PATH (the daemon's
// PATH can be short).
var Bins = []string{"/usr/bin/redis-server", "/usr/local/bin/redis-server"}

// Find returns the redis-server binary.
func Find() (string, error) {
	if p, err := exec.LookPath("redis-server"); err == nil {
		return p, nil
	}
	for _, p := range Bins {
		if st, err := os.Stat(p); err == nil && !st.IsDir() {
			return p, nil
		}
	}
	return "", errors.New("Redis is not installed")
}

// Spec runs redis-server on 127.0.0.1:port.
func Spec(root, bin string, port int) supervisor.Spec {
	return supervisor.Spec{
		Name: SpecName,
		Path: bin,
		Args: []string{
			"--port", fmt.Sprint(port),
			"--bind", "127.0.0.1",
			"--protected-mode", "yes",
			"--daemonize", "no",
			"--dir", Dir(root),
			"--databases", fmt.Sprint(Databases),
			"--save", "3600 1 300 100",
			"--appendonly", "no",
			"--logfile", "",
		},
		LogFile: filepath.Join(paths.Logs(root), "redis.log"),
	}
}

var versionRe = regexp.MustCompile(`v=(\d+\.\d+(\.\d+)?)`)

var (
	verMu    sync.Mutex
	verCache = map[string]string{}
)

// Version is the server's version ("7.0.15"), from redis-server --version.
func Version(bin string) string {
	verMu.Lock()
	defer verMu.Unlock()
	if v, ok := verCache[bin]; ok {
		return v
	}
	out, _ := exec.Command(bin, "--version").Output()
	v := ""
	if m := versionRe.FindSubmatch(out); m != nil {
		v = string(m[1])
	}
	verCache[bin] = v
	return v
}

// Ping reports whether a Redis answers on 127.0.0.1:port.
func Ping(port int, timeout time.Duration) error {
	c, err := net.DialTimeout("tcp", fmt.Sprintf("127.0.0.1:%d", port), timeout)
	if err != nil {
		return err
	}
	defer c.Close()
	_ = c.SetDeadline(time.Now().Add(timeout))
	if _, err := c.Write([]byte("PING\r\n")); err != nil {
		return err
	}
	line, err := bufio.NewReader(c).ReadString('\n')
	if err != nil {
		return err
	}
	if strings.TrimSpace(line) != "+PONG" {
		return fmt.Errorf("something other than Redis answers on port %d (%q)", port, strings.TrimSpace(line))
	}
	return nil
}

// Prefix is a site's key prefix.
func Prefix(site string) string { return site + ":" }

// Flush empties one database (a site's cache).
func Flush(port, db int, timeout time.Duration) error {
	c, err := net.DialTimeout("tcp", fmt.Sprintf("127.0.0.1:%d", port), timeout)
	if err != nil {
		return fmt.Errorf("Redis isn't answering: %w", err)
	}
	defer c.Close()
	_ = c.SetDeadline(time.Now().Add(timeout))
	if _, err := fmt.Fprintf(c, "SELECT %d\r\nFLUSHDB\r\n", db); err != nil {
		return err
	}
	r := bufio.NewReader(c)
	for range 2 {
		line, err := r.ReadString('\n')
		if err != nil {
			return err
		}
		if line = strings.TrimSpace(line); line != "+OK" {
			return fmt.Errorf("Redis: %s", strings.TrimPrefix(line, "-"))
		}
	}
	return nil
}
