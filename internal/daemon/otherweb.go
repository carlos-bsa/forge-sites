package daemon

import (
	"fmt"
	"net"
	"os/exec"
	"strings"

	"forgesites/internal/api"
)

// otherWeb are web servers teams often have in WSL from before ForgeSites.
var otherWeb = []struct{ unit, label string }{
	{"apache2", "Apache"}, {"nginx", "nginx"}, {"lighttpd", "lighttpd"}, {"caddy", "Caddy (system)"},
}

// OtherWeb reports which of them are installed, and whether they run.
func OtherWeb() []api.WebService {
	args := []string{"show", "--no-pager", "-p", "Id,LoadState,ActiveState,UnitFileState"}
	for _, w := range otherWeb {
		args = append(args, w.unit+".service")
	}
	out, err := exec.Command("systemctl", args...).Output()
	if err != nil && len(out) == 0 {
		return nil
	}
	return parseOtherWeb(string(out))
}

func parseOtherWeb(out string) []api.WebService {
	var list []api.WebService
	for _, block := range strings.Split(strings.TrimSpace(out), "\n\n") {
		f := map[string]string{}
		for _, l := range strings.Split(block, "\n") {
			if k, v, ok := strings.Cut(l, "="); ok {
				f[k] = strings.TrimSpace(v)
			}
		}
		if f["LoadState"] != "loaded" {
			continue
		}
		unit := strings.TrimSuffix(f["Id"], ".service")
		label := unit
		for _, w := range otherWeb {
			if w.unit == unit {
				label = w.label
			}
		}
		list = append(list, api.WebService{Name: unit, Label: label,
			Running: f["ActiveState"] == "active" || f["ActiveState"] == "activating",
			Enabled: f["UnitFileState"] == "enabled"})
	}
	return list
}

// portBusy reports whether something already listens on the TCP port.
func portBusy(port int) bool {
	ln, err := net.Listen("tcp", fmt.Sprintf(":%d", port))
	if err != nil {
		return true
	}
	ln.Close()
	return false
}
