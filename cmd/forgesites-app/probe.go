package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"forgesites/internal/api"
)

// Every wsl.exe call costs a second or more (more while WSL wakes up), so the
// app asks for everything it needs at startup and on each refresh in ONE call.

// wslState is what one probe of WSL tells the app.
type wslState struct {
	User      string // WSL user ForgeSites runs as
	Unit      bool   // forgesites.service is installed
	Active    bool   // forgesites.service is running (true on a WSL without systemd)
	SHA       string // sha256 of /usr/local/bin/forgesites, "" when not installed, "siteman" when only SiteMan's is (0.21.0 and older: the next update moves it over)
	Dir       string // ForgeSites' data directory
	Token     string // API token, "" before setup
	APIPort   int
	SystemdOK bool
}

const probeScript = `echo "user=$(id -un)"
d=` + "`" + dataDirScript + "`" + `
echo "dir=$d"
echo "token=$(cat "$d/api-token" 2>/dev/null)"
p=$(grep -o '"api"[^0-9]*[0-9]*' "$d/config.json" 2>/dev/null | grep -o '[0-9]*$')
echo "port=$p"
if test -x /usr/local/bin/forgesites; then echo "sha=$(sha256sum /usr/local/bin/forgesites | cut -d' ' -f1)"
elif test -x /usr/local/bin/siteman; then echo "sha=siteman"; fi
if test -d /run/systemd/system; then
  echo systemd=1
  systemctl cat forgesites.service >/dev/null 2>&1 && echo unit=1
  echo "active=$(systemctl is-active forgesites.service 2>/dev/null)"
fi`

func probe() (wslState, error) {
	out, err := wsl(probeScript)
	if err != nil {
		return wslState{}, fmt.Errorf("can't reach WSL: %w", err)
	}
	return parseProbe(out), nil
}

func parseProbe(out string) wslState {
	s := wslState{APIPort: 53581}
	active := ""
	for _, line := range strings.Split(out, "\n") {
		k, v, ok := strings.Cut(strings.TrimSpace(line), "=")
		if !ok {
			continue
		}
		switch k {
		case "user":
			s.User = v
		case "dir":
			s.Dir = v
		case "token":
			s.Token = v
		case "port":
			if n, err := strconv.Atoi(v); err == nil && n > 0 {
				s.APIPort = n
			}
		case "sha":
			s.SHA = v
		case "systemd":
			s.SystemdOK = true
		case "unit":
			s.Unit = true
		case "active":
			active = v
		}
	}
	switch active {
	case "active", "activating", "reloading":
		s.Active = true
	}
	if !s.SystemdOK {
		s.Active, s.Unit = true, true // nothing to go by: try the API
	}
	return s
}

func (s wslState) base() string { return fmt.Sprintf("http://127.0.0.1:%d", s.APIPort) }

// The last data the app showed, kept on Windows so a new window shows your
// sites at once while WSL wakes up and ForgeSites answers.

func cacheFile() string {
	dir := appDataDir()
	if dir == "" {
		return ""
	}
	return filepath.Join(dir, "last.json")
}

type lastState struct {
	Status api.Status
	Sites  []api.SiteView
}

func saveLast(st api.Status, sites []api.SiteView) {
	f := cacheFile()
	if f == "" {
		return
	}
	data, err := json.Marshal(lastState{st, sites})
	if err != nil {
		return
	}
	_ = os.MkdirAll(filepath.Dir(f), 0o755)
	_ = os.WriteFile(f, data, 0o644)
}

func loadLast() (lastState, bool) {
	f := cacheFile()
	if f == "" {
		return lastState{}, false
	}
	data, err := os.ReadFile(f)
	if err != nil {
		return lastState{}, false
	}
	var l lastState
	if json.Unmarshal(data, &l) != nil || len(l.Sites) == 0 && l.Status.Version == "" {
		return lastState{}, false
	}
	return l, true
}
