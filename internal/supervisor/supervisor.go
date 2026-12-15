// Package supervisor keeps child processes (php-fpm, mariadbd, mailpit, ...)
// running: it restarts them with backoff when they exit and stops them, with
// their whole process group, on request.
package supervisor

import (
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"forgesites/internal/api"
	"sort"
	"sync"
	"syscall"
	"time"
)

// Spec describes one process. Two equal specs are the same process.
type Spec struct {
	Name    string
	Path    string
	Args    []string
	Env     []string // added to the daemon's environment
	Dir     string
	LogFile string // stdout and stderr are appended here
}

// State of a process, for status output.
type State = api.ProcState

// Supervisor manages named processes.
type Supervisor struct {
	mu    sync.Mutex
	procs map[string]*proc
	// MinBackoff and MaxBackoff bound the wait between restarts.
	MinBackoff, MaxBackoff time.Duration
}

type proc struct {
	spec  Spec
	stop  chan struct{}
	done  chan struct{}
	mu    sync.Mutex
	state State
}

// New returns an empty supervisor.
func New() *Supervisor {
	return &Supervisor{procs: map[string]*proc{}, MinBackoff: time.Second, MaxBackoff: 30 * time.Second}
}

// Ensure makes sure exactly spec runs under spec.Name: a running process with
// a different spec is stopped and replaced; an identical one is left alone.
func (s *Supervisor) Ensure(spec Spec) {
	s.mu.Lock()
	old := s.procs[spec.Name]
	if old != nil && reflect.DeepEqual(old.spec, spec) {
		s.mu.Unlock()
		return
	}
	delete(s.procs, spec.Name)
	s.mu.Unlock()
	if old != nil {
		old.halt()
	}
	p := &proc{spec: spec, stop: make(chan struct{}), done: make(chan struct{}),
		state: State{Name: spec.Name}}
	s.mu.Lock()
	s.procs[spec.Name] = p
	s.mu.Unlock()
	go s.loop(p)
}

// Stop stops the process called name, if any, and waits for it to exit.
func (s *Supervisor) Stop(name string) {
	s.mu.Lock()
	p := s.procs[name]
	delete(s.procs, name)
	s.mu.Unlock()
	if p != nil {
		p.halt()
	}
}

// StopAll stops every process.
func (s *Supervisor) StopAll() {
	s.mu.Lock()
	names := make([]string, 0, len(s.procs))
	for n := range s.procs {
		names = append(names, n)
	}
	s.mu.Unlock()
	var wg sync.WaitGroup
	for _, n := range names {
		wg.Add(1)
		go func(n string) { defer wg.Done(); s.Stop(n) }(n)
	}
	wg.Wait()
}

// Names lists the managed process names.
func (s *Supervisor) Names() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]string, 0, len(s.procs))
	for n := range s.procs {
		out = append(out, n)
	}
	sort.Strings(out)
	return out
}

// States reports every process.
func (s *Supervisor) States() []State {
	s.mu.Lock()
	ps := make([]*proc, 0, len(s.procs))
	for _, p := range s.procs {
		ps = append(ps, p)
	}
	s.mu.Unlock()
	out := make([]State, 0, len(ps))
	for _, p := range ps {
		p.mu.Lock()
		out = append(out, p.state)
		p.mu.Unlock()
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}

func (p *proc) halt() {
	close(p.stop)
	<-p.done
}

func (s *Supervisor) loop(p *proc) {
	defer close(p.done)
	backoff := s.MinBackoff
	for {
		started := time.Now()
		cmd, err := start(p.spec)
		if err == nil {
			p.set(func(st *State) { st.Running, st.PID, st.Since, st.LastErr = true, cmd.Process.Pid, started, "" })
			exited := make(chan error, 1)
			go func() { exited <- cmd.Wait() }()
			select {
			case <-p.stop:
				terminate(cmd, exited)
				p.set(func(st *State) { st.Running, st.PID = false, 0 })
				return
			case err = <-exited:
				if err == nil {
					err = fmt.Errorf("exited")
				}
			}
			if time.Since(started) > time.Minute {
				backoff = s.MinBackoff // it ran fine for a while: restart quickly
			}
		}
		p.set(func(st *State) { st.Running, st.PID, st.LastErr = false, 0, err.Error(); st.Restarts++ })
		select {
		case <-p.stop:
			return
		case <-time.After(backoff):
		}
		if backoff *= 2; backoff > s.MaxBackoff {
			backoff = s.MaxBackoff
		}
	}
}

func (p *proc) set(fn func(*State)) {
	p.mu.Lock()
	fn(&p.state)
	p.mu.Unlock()
}

func start(spec Spec) (*exec.Cmd, error) {
	cmd := exec.Command(spec.Path, spec.Args...)
	cmd.Dir = spec.Dir
	cmd.Env = append(os.Environ(), spec.Env...)
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	var out io.Writer = io.Discard
	if spec.LogFile != "" {
		if err := os.MkdirAll(filepath.Dir(spec.LogFile), 0o700); err != nil {
			return nil, err
		}
		f, err := os.OpenFile(spec.LogFile, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
		if err != nil {
			return nil, err
		}
		defer f.Close() // the child keeps its own copy of the descriptor
		out = f
	}
	cmd.Stdout, cmd.Stderr = out, out
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	return cmd, nil
}

// terminate sends SIGTERM to the process group, then SIGKILL after 10 seconds.
func terminate(cmd *exec.Cmd, exited <-chan error) {
	pgid := -cmd.Process.Pid
	_ = syscall.Kill(pgid, syscall.SIGTERM)
	select {
	case <-exited:
	case <-time.After(10 * time.Second):
		_ = syscall.Kill(pgid, syscall.SIGKILL)
		<-exited
	}
}
