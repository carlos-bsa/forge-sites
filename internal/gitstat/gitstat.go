// Package gitstat reads a site folder's git state (branch, uncommitted
// changes, ahead/behind its remote) and creates branches. SiteMan never
// commits, pulls or pushes: that stays in the editor or terminal.
//
// The daemon runs as root, so git runs as the folder's owner: no
// "dubious ownership" warnings, and files git writes in .git stay theirs.
package gitstat

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"siteman/internal/api"
)

// Status is a folder's git state; nil when the folder isn't a git repository.
type Status = api.GitStatus

// Read returns dir's git state, or nil when dir has no .git or git is missing.
func Read(dir string) (*Status, error) {
	if _, err := os.Stat(filepath.Join(dir, ".git")); err != nil {
		return nil, nil
	}
	// --no-optional-locks: a status from SiteMan never takes index.lock, so it
	// can't get in the way of the developer's own git.
	out, err := run(dir, 10*time.Second, "--no-optional-locks", "status", "--porcelain=v2", "--branch", "--untracked-files=normal")
	if err != nil {
		return nil, err
	}
	return Parse(out), nil
}

// Parse reads `git status --porcelain=v2 --branch` output.
func Parse(out []byte) *Status {
	s := &Status{}
	for _, line := range strings.Split(string(out), "\n") {
		switch {
		case strings.HasPrefix(line, "# branch.head "):
			s.Branch = strings.TrimPrefix(line, "# branch.head ")
			if s.Branch == "(detached)" {
				s.Branch, s.Detached = "", true
			}
		case strings.HasPrefix(line, "# branch.oid "):
			if oid := strings.TrimPrefix(line, "# branch.oid "); len(oid) >= 7 && oid != "(initial)" {
				s.Commit = oid[:7]
			}
		case strings.HasPrefix(line, "# branch.upstream "):
			s.Upstream = strings.TrimPrefix(line, "# branch.upstream ")
		case strings.HasPrefix(line, "# branch.ab "):
			for _, f := range strings.Fields(strings.TrimPrefix(line, "# branch.ab ")) {
				n, _ := strconv.Atoi(f[1:])
				if f[0] == '+' {
					s.Ahead = n
				} else {
					s.Behind = n
				}
			}
		case line == "" || strings.HasPrefix(line, "#"):
		default:
			s.Changed++ // 1/2 changed, u unmerged, ? untracked
		}
	}
	return s
}

// NewBranch creates branch name from the current commit and switches to it.
// Uncommitted changes come along (git switch -c keeps them).
func NewBranch(dir, name string) error {
	name = strings.TrimSpace(name)
	if name == "" {
		return errors.New("type a branch name")
	}
	if _, err := os.Stat(filepath.Join(dir, ".git")); err != nil {
		return errors.New("this site isn't a git repository")
	}
	if _, err := run(dir, 10*time.Second, "check-ref-format", "--branch", name); err != nil {
		return fmt.Errorf("%q isn't a valid branch name (no spaces, ~ ^ : ? * [ or ..)", name)
	}
	if _, err := run(dir, 10*time.Second, "rev-parse", "--verify", "--quiet", "refs/heads/"+name); err == nil {
		return fmt.Errorf("a branch named %q already exists", name)
	}
	_, err := run(dir, 30*time.Second, "switch", "-c", name)
	return err
}

func run(dir string, timeout time.Duration, args ...string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, "git", append([]string{"-C", dir}, args...)...)
	cmd.Env = append(os.Environ(), "GIT_TERMINAL_PROMPT=0", "LC_ALL=C")
	asOwner(cmd, dir)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		msg := strings.TrimSpace(stderr.String())
		if msg == "" {
			msg = err.Error()
		}
		return out, errors.New("git: " + msg)
	}
	return out, nil
}

// Cache keeps each folder's state for a few seconds, so the app's refresh
// every 10s doesn't run git on every site each time it asks.
type Cache struct {
	TTL time.Duration
	mu  sync.Mutex
	m   map[string]cached
}

type cached struct {
	at time.Time
	s  *Status
}

// Get returns the state of each dir (nil entries for non-repositories), reading
// stale ones in parallel.
func (c *Cache) Get(dirs []string) []*Status {
	out := make([]*Status, len(dirs))
	var wg sync.WaitGroup
	sem := make(chan struct{}, 8)
	now := time.Now()
	for i, dir := range dirs {
		c.mu.Lock()
		e, ok := c.m[dir]
		c.mu.Unlock()
		if ok && now.Sub(e.at) < c.TTL {
			out[i] = e.s
			continue
		}
		wg.Add(1)
		go func(i int, dir string) {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()
			s, err := Read(dir)
			if err != nil {
				s = &Status{Error: err.Error()}
			}
			out[i] = s
			c.mu.Lock()
			if c.m == nil {
				c.m = map[string]cached{}
			}
			c.m[dir] = cached{time.Now(), s}
			c.mu.Unlock()
		}(i, dir)
	}
	wg.Wait()
	return out
}

// Forget drops dir's cached state (after a branch change).
func (c *Cache) Forget(dir string) {
	c.mu.Lock()
	delete(c.m, dir)
	c.mu.Unlock()
}
