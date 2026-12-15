// Package gitstat reads a site folder's git state (branch, uncommitted
// changes, ahead/behind its remote) and creates branches. ForgeSites never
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

	"forgesites/internal/api"
)

// Status is a folder's git state; nil when the folder isn't a git repository.
type Status = api.GitStatus

// Read returns dir's git state, or nil when dir has no .git or git is missing.
func Read(dir string) (*Status, error) {
	if _, err := os.Stat(filepath.Join(dir, ".git")); err != nil {
		return nil, nil
	}
	// --no-optional-locks: a status from ForgeSites never takes index.lock, so it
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

// Branches lists dir's local branches and remote-tracking branches
// (origin/x), most recently committed first.
func Branches(dir string) (*api.GitBranches, error) {
	if _, err := os.Stat(filepath.Join(dir, ".git")); err != nil {
		return nil, errors.New("this site isn't a git repository")
	}
	out, err := run(dir, 15*time.Second, "for-each-ref", "--sort=-committerdate",
		"--format=%(refname)", "refs/heads", "refs/remotes")
	if err != nil {
		return nil, err
	}
	b := &api.GitBranches{Local: []string{}, Remote: []string{}}
	for _, ref := range strings.Split(strings.TrimSpace(string(out)), "\n") {
		switch {
		case strings.HasPrefix(ref, "refs/heads/"):
			b.Local = append(b.Local, strings.TrimPrefix(ref, "refs/heads/"))
		case strings.HasPrefix(ref, "refs/remotes/") && !strings.HasSuffix(ref, "/HEAD"):
			b.Remote = append(b.Remote, strings.TrimPrefix(ref, "refs/remotes/"))
		}
	}
	if st, err := Read(dir); err == nil && st != nil {
		b.Current = st.Branch
	}
	return b, nil
}

// Switch checks out branch. A remote branch (origin/x) switches to the local
// branch x, creating it to track origin/x when there isn't one yet.
// Uncommitted changes come along unless they clash with the other branch;
// then git refuses and nothing changes.
func Switch(dir, branch string) error {
	branch = strings.TrimSpace(branch)
	if branch == "" {
		return errors.New("pick a branch")
	}
	if exists(dir, "refs/heads/"+branch) {
		_, err := run(dir, 60*time.Second, "switch", "--", branch)
		return friendly(err)
	}
	if exists(dir, "refs/remotes/"+branch) {
		local := branch[strings.Index(branch, "/")+1:]
		if exists(dir, "refs/heads/"+local) {
			_, err := run(dir, 60*time.Second, "switch", "--", local)
			return friendly(err)
		}
		_, err := run(dir, 60*time.Second, "switch", "-c", local, "--track", branch)
		return friendly(err)
	}
	return fmt.Errorf("there's no branch %q", branch)
}

// NewBranch creates branch name from base (a local or remote branch; "" is
// the current commit) and switches to it. Uncommitted changes come along.
// A new branch doesn't track its base: pushing it later creates it on the
// remote under its own name.
func NewBranch(dir, name, base string) error {
	name, base = strings.TrimSpace(name), strings.TrimSpace(base)
	if name == "" {
		return errors.New("type a branch name")
	}
	if _, err := os.Stat(filepath.Join(dir, ".git")); err != nil {
		return errors.New("this site isn't a git repository")
	}
	if _, err := run(dir, 10*time.Second, "check-ref-format", "--branch", name); err != nil {
		return fmt.Errorf("%q isn't a valid branch name (no spaces, ~ ^ : ? * [ or ..)", name)
	}
	if exists(dir, "refs/heads/"+name) {
		return fmt.Errorf("a branch named %q already exists", name)
	}
	args := []string{"switch", "--no-track", "-c", name}
	if base != "" {
		if !exists(dir, "refs/heads/"+base) && !exists(dir, "refs/remotes/"+base) {
			return fmt.Errorf("there's no branch %q", base)
		}
		args = append(args, base)
	}
	_, err := run(dir, 60*time.Second, args...)
	return friendly(err)
}

// Fetch updates the remote branches (git fetch --all --prune). It never
// changes local branches or files. SSH keys with a passphrase can't be
// asked for here, so it fails instead of waiting.
func Fetch(dir string) error {
	if _, err := os.Stat(filepath.Join(dir, ".git")); err != nil {
		return errors.New("this site isn't a git repository")
	}
	_, err := run(dir, 2*time.Minute, "fetch", "--all", "--prune")
	if err != nil {
		return fmt.Errorf("couldn't reach the remote (%v). Fetch from your terminal or editor once to check your SSH key", err)
	}
	return nil
}

func exists(dir, ref string) bool {
	_, err := run(dir, 10*time.Second, "show-ref", "--verify", "--quiet", ref)
	return err == nil
}

// friendly turns git's "would be overwritten" refusal into something to do.
func friendly(err error) error {
	if err == nil {
		return nil
	}
	msg := err.Error()
	if strings.Contains(msg, "would be overwritten") {
		var files []string
		for _, l := range strings.Split(msg, "\n") {
			if strings.HasPrefix(l, "\t") {
				files = append(files, strings.TrimSpace(l))
			}
		}
		out := "Your uncommitted changes clash with that branch, so git didn't switch. Commit or stash them first"
		if len(files) > 0 {
			if len(files) > 5 {
				files = append(files[:5], "...")
			}
			out += ": " + strings.Join(files, ", ")
		}
		return errors.New(out + ".")
	}
	return err
}

func run(dir string, timeout time.Duration, args ...string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, "git", append([]string{"-C", dir}, args...)...)
	cmd.Env = append(os.Environ(), "GIT_TERMINAL_PROMPT=0", "LC_ALL=C",
		"GIT_SSH_COMMAND=ssh -o BatchMode=yes -o ConnectTimeout=15")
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
