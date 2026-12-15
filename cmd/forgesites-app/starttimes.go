package main

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"

	"forgesites/internal/client"
)

// startTimes records how long each step of opening the app took, shown on
// About ("Last start"), so a slow start can be pinned on its step.
var startTimes = &stepTimes{t0: time.Now()}

type stepTimes struct {
	mu    sync.Mutex
	t0    time.Time
	steps []string
}

func (s *stepTimes) mark(step string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.steps = append(s.steps, fmt.Sprintf("%s %.1fs", step, time.Since(s.t0).Seconds()))
}

func (s *stepTimes) String() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return strings.Join(s.steps, " · ")
}

// useAgent connects to the agent with what the startup probe found, waiting
// up to 10 seconds for it to answer (it was maybe just started).
func (u *ui) useAgent(s wslState) {
	c := client.New(s.base(), s.Token)
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		var v any
		if c.Do("GET", "/v1/status", nil, &v) == nil {
			u.mu.Lock()
			u.client = c
			u.mu.Unlock()
			return
		}
		time.Sleep(300 * time.Millisecond)
	}
}

// watchSlowStart saves what the app is doing (every goroutine's stack) if the
// window hasn't appeared after 3 seconds, so a slow start can be pinned on
// the exact call. About offers it to copy.
func watchSlowStart() {
	go func() {
		time.Sleep(3 * time.Second)
		if strings.Contains(startTimes.String(), "window") {
			return
		}
		buf := make([]byte, 1<<20)
		n := runtime.Stack(buf, true)
		if f := slowStartFile(); f != "" {
			_ = os.WriteFile(f, []byte("Steps so far: "+startTimes.String()+"\n\n"+string(buf[:n])), 0o644)
		}
	}()
}

func slowStartFile() string {
	if f := cacheFile(); f != "" {
		return filepath.Join(filepath.Dir(f), "slow-start.txt")
	}
	return ""
}

// slowStartReport is the last slow start's report, if there is one.
func slowStartReport() string {
	if f := slowStartFile(); f != "" {
		if data, err := os.ReadFile(f); err == nil {
			return string(data)
		}
	}
	return ""
}
