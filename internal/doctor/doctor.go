// Package doctor checks what ForgeSites depends on and prints the fix for each
// problem.
package doctor

import (
	"fmt"
	"io"
	"net"
	"os/exec"
	"strings"
	"time"

	"forgesites/internal/api"
	"forgesites/internal/client"
	"forgesites/internal/config"
	"forgesites/internal/mailpit"
	"forgesites/internal/mariadb"
	"forgesites/internal/paths"
	"forgesites/internal/php"
	"forgesites/internal/setup"
)

// Check is one result.
type Check struct {
	Name string
	OK   bool
	Info string // what was found, or the fix
}

// Checks runs every check.
func Checks(root string) []Check {
	store, err := config.Open(paths.Config(root))
	if err != nil {
		return []Check{{"config", false, err.Error()}}
	}
	cfg := store.Get()
	var out []Check

	out = append(out, Check{"systemd", setup.SystemdRunning(),
		ifElse(setup.SystemdRunning(), "running", "not running; in WSL add [boot] systemd=true to /etc/wsl.conf and run `wsl --shutdown`")})

	inst := php.Installed()
	out = append(out, Check{"php", len(inst) > 0,
		ifElse(len(inst) > 0, "installed: "+strings.Join(inst, ", "), "none installed; run `forgesites php install "+cfg.DefaultPHP+"`")})

	if sys, err := mariadb.FindSystem(); err == nil && cfg.MariaDBSource != "forgesites" {
		up := mariadb.SystemSocket() != ""
		out = append(out, Check{"mariadb", up, ifElse(up, sys.Version+" (Ubuntu's), port "+fmt.Sprint(cfg.Ports.MariaDB),
			sys.Version+" is installed but not running: sudo systemctl start mariadb")})
	} else if cfg.MariaDB == "" {
		out = append(out, Check{"mariadb", false, "none yet; pick a version in Setup, or `forgesites db install 10.6` then `forgesites db use 10.6`"})
	} else if _, err := mariadb.Find(root, cfg.MariaDB); err != nil {
		out = append(out, Check{"mariadb", false, err.Error()})
	} else {
		out = append(out, Check{"mariadb", true, cfg.MariaDB + " (run by ForgeSites), port " + fmt.Sprint(cfg.Ports.MariaDB)})
	}
	if _, err := mailpit.Find(root); err != nil {
		out = append(out, Check{"mailpit", false, "not installed; `forgesites mail install` (until then PHP mail fails instead of sending)"})
	} else {
		out = append(out, Check{"mailpit", true, "inbox at mailpit." + cfg.TLD})
	}

	running := daemonUp(root)
	out = append(out, Check{"daemon", running,
		ifElse(running, "answering on port "+fmt.Sprint(cfg.Ports.API), "not answering; run `forgesites setup`, or `forgesites start`")})

	for _, p := range []int{cfg.Ports.HTTP, cfg.Ports.HTTPS} {
		owner := portOwner(p)
		ok := owner == "" || strings.Contains(owner, "forgesites")
		info := "free"
		if owner != "" {
			info = "used by " + owner
		}
		if !ok {
			info += fmt.Sprintf("; stop it, e.g. `sudo systemctl disable --now %s`", serviceGuess(owner))
		}
		out = append(out, Check{fmt.Sprintf("port %d", p), ok, info})
	}

	if setup.IsWSL() {
		out = append(out, Check{"dns", true, "WSL: .test names are handled by the Windows helper (phase 1, next step)"})
	} else {
		addrs, err := net.LookupHost("forgesites-check." + cfg.TLD)
		ok := err == nil && len(addrs) > 0 && addrs[0] == "127.0.0.1"
		out = append(out, Check{"dns", ok, ifElse(ok, "*."+cfg.TLD+" resolves to 127.0.0.1", "*."+cfg.TLD+" doesn't resolve; run `forgesites setup`")})
	}
	return out
}

// Run prints the checks.
func Run(w io.Writer, root string) error {
	bad := 0
	for _, c := range Checks(root) {
		mark := "ok "
		if !c.OK {
			mark = "!! "
			bad++
		}
		fmt.Fprintf(w, "%s %-10s %s\n", mark, c.Name, c.Info)
	}
	if bad > 0 {
		return fmt.Errorf("%d problem(s) found", bad)
	}
	return nil
}

func daemonUp(root string) bool {
	c, err := client.Local(root)
	if err != nil {
		return false
	}
	c.HTTP.Timeout = 2 * time.Second
	var st api.Status
	return c.Do("GET", "/v1/status", nil, &st) == nil
}

// portOwner names the program listening on TCP port p, "" when free.
func portOwner(p int) string {
	ln, err := net.Listen("tcp", fmt.Sprintf(":%d", p))
	if err == nil {
		ln.Close()
		return ""
	}
	out, err := exec.Command("ss", "-Hltnp", fmt.Sprintf("sport = :%d", p)).Output()
	if err != nil || len(out) == 0 {
		return "another program"
	}
	s := string(out)
	if i := strings.Index(s, `(("`); i >= 0 {
		s = s[i+3:]
		if j := strings.Index(s, `"`); j >= 0 {
			return s[:j]
		}
	}
	return "another program"
}

func serviceGuess(owner string) string {
	switch {
	case strings.Contains(owner, "nginx"):
		return "nginx"
	case strings.Contains(owner, "apache"), strings.Contains(owner, "httpd"):
		return "apache2"
	case strings.Contains(owner, "docker"):
		return "docker (Lando's proxy: `lando poweroff`)"
	}
	return owner
}

func ifElse(c bool, a, b string) string {
	if c {
		return a
	}
	return b
}
