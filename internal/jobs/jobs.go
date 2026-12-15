// Package jobs runs long commands (Pantheon pulls and pushes) in the daemon,
// so they keep going when the app's window or the app itself closes. Each
// job writes its output to a log the app reads back from any offset, and its
// state to a .json next to it, so finished jobs survive a daemon restart.
package jobs

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

// States of a job.
const (
	Running     = "running"
	Done        = "done"
	Failed      = "failed"
	Interrupted = "interrupted" // the daemon stopped while it ran
)

// Job is one run of a command for a site.
type Job struct {
	ID      string    `json:"id"`
	Site    string    `json:"site"`
	Title   string    `json:"title"` // "Pull from acme.live"
	Kind    string    `json:"kind"`  // "pull" or "push"
	State   string    `json:"state"`
	Error   string    `json:"error,omitempty"`
	Started time.Time `json:"started"`
	Ended   time.Time `json:"ended,omitzero"`
}

// Keep is how many finished jobs are kept per site.
const Keep = 5

// ErrBusy means the site already has a job running.
var ErrBusy = errors.New("already running")

// Manager starts jobs and remembers them.
type Manager struct {
	dir  string
	mu   sync.Mutex
	jobs map[string]*Job
	now  func() time.Time
}

// Open loads the jobs in dir; any that were running are marked interrupted.
func Open(dir string) (*Manager, error) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	m := &Manager{dir: dir, jobs: map[string]*Job{}, now: time.Now}
	files, _ := filepath.Glob(filepath.Join(dir, "*.json"))
	for _, f := range files {
		data, err := os.ReadFile(f)
		if err != nil {
			continue
		}
		var j Job
		if json.Unmarshal(data, &j) != nil || j.ID == "" {
			continue
		}
		if j.State == Running {
			j.State, j.Error, j.Ended = Interrupted, "ForgeSites stopped while this was running", m.now()
			m.save(&j)
		}
		m.jobs[j.ID] = &j
	}
	return m, nil
}

// Start runs cmd for site in the background. It fails with ErrBusy when
// the site already has a job running.
func (m *Manager) Start(site, kind, title string, cmd *exec.Cmd) (Job, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, j := range m.jobs {
		if j.Site == site && j.State == Running {
			return *j, fmt.Errorf("%s: %w (%s)", site, ErrBusy, j.Title)
		}
	}
	now := m.now()
	j := &Job{ID: fmt.Sprintf("%s-%s-%d", now.Format("20060102-150405"), site, now.Nanosecond()%1000),
		Site: site, Title: title, Kind: kind, State: Running, Started: now}
	logf, err := os.OpenFile(m.logPath(j.ID), os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644)
	if err != nil {
		return Job{}, err
	}
	cmd.Stdout, cmd.Stderr = logf, logf
	if err := cmd.Start(); err != nil {
		logf.Close()
		return Job{}, err
	}
	m.jobs[j.ID] = j
	m.save(j)
	m.prune(site)
	go func() {
		err := cmd.Wait()
		logf.Close()
		m.mu.Lock()
		defer m.mu.Unlock()
		j.Ended = m.now()
		if err != nil {
			j.State, j.Error = Failed, lastLine(m.logPath(j.ID), err)
		} else {
			j.State = Done
		}
		m.save(j)
	}()
	return *j, nil
}

// List returns every job, newest first.
func (m *Manager) List() []Job {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make([]Job, 0, len(m.jobs))
	for _, j := range m.jobs {
		out = append(out, *j)
	}
	sort.Slice(out, func(a, b int) bool { return out[a].Started.After(out[b].Started) })
	return out
}

// Get returns a job and its log from byte offset from on, with the offset
// to ask for next time.
func (m *Manager) Get(id string, from int64) (Job, string, int64, error) {
	m.mu.Lock()
	j, ok := m.jobs[id]
	var copy Job
	if ok {
		copy = *j
	}
	m.mu.Unlock()
	if !ok {
		return Job{}, "", 0, os.ErrNotExist
	}
	f, err := os.Open(m.logPath(id))
	if err != nil {
		return copy, "", from, nil
	}
	defer f.Close()
	if from > 0 {
		if _, err := f.Seek(from, io.SeekStart); err != nil {
			return copy, "", from, nil
		}
	}
	data, _ := io.ReadAll(io.LimitReader(f, 1<<20))
	return copy, string(data), from + int64(len(data)), nil
}

func (m *Manager) logPath(id string) string  { return filepath.Join(m.dir, id+".log") }
func (m *Manager) jsonPath(id string) string { return filepath.Join(m.dir, id+".json") }

// save writes a job's state; called with m.mu held (or before m is shared).
func (m *Manager) save(j *Job) {
	data, _ := json.MarshalIndent(j, "", "  ")
	_ = os.WriteFile(m.jsonPath(j.ID), append(data, '\n'), 0o644)
}

// prune keeps the newest Keep finished jobs of a site; called with m.mu held.
func (m *Manager) prune(site string) {
	var done []*Job
	for _, j := range m.jobs {
		if j.Site == site && j.State != Running {
			done = append(done, j)
		}
	}
	sort.Slice(done, func(a, b int) bool { return done[a].Started.After(done[b].Started) })
	for _, j := range done[min(len(done), Keep):] {
		delete(m.jobs, j.ID)
		os.Remove(m.jsonPath(j.ID))
		os.Remove(m.logPath(j.ID))
	}
}

// lastLine is the last non-empty line of a log, for a failed job's error.
func lastLine(path string, fallback error) string {
	data, _ := os.ReadFile(path)
	if len(data) > 64<<10 {
		data = data[len(data)-64<<10:]
	}
	lines := strings.Split(strings.ReplaceAll(string(data), "\r", "\n"), "\n")
	for i := len(lines) - 1; i >= 0; i-- {
		if l := strings.TrimSpace(lines[i]); l != "" {
			return strings.TrimPrefix(l, "forgesites: ")
		}
	}
	return fallback.Error()
}

// Forget removes a site's finished jobs and their logs (the site is gone).
func (m *Manager) Forget(site string) int {
	m.mu.Lock()
	defer m.mu.Unlock()
	n := 0
	for id, j := range m.jobs {
		if j.Site == site && j.State != Running {
			delete(m.jobs, id)
			os.Remove(m.jsonPath(id))
			os.Remove(m.logPath(id))
			n++
		}
	}
	return n
}
