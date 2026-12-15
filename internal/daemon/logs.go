package daemon

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"

	"forgesites/internal/config"
	"forgesites/internal/paths"
)

// handleDebug switches a site's WordPress debug mode.
func (d *Daemon) handleDebug(w http.ResponseWriter, r *http.Request) {
	var req struct {
		On bool `json:"on"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		reply(w, nil, badRequest(err))
		return
	}
	if err := d.updateSite(r.PathValue("name"), func(s *config.Site) { s.Debug = req.On }); err != nil {
		reply(w, nil, err)
		return
	}
	reply(w, nil, d.Sync()) // rewrites the local config
}

func (d *Daemon) logFile(site, kind string) (string, error) {
	if !config.ValidLabel(site) {
		return "", badRequest(fmt.Errorf("invalid site %q", site))
	}
	switch kind {
	case "", "php":
		return paths.SiteErrorLog(d.Root, site), nil
	case "requests":
		return paths.SiteAccessLog(d.Root, site), nil
	}
	return "", badRequest(fmt.Errorf("unknown log %q", kind))
}

// handleLogs returns the end of a site's PHP error log or request log.
func (d *Daemon) handleLogs(w http.ResponseWriter, r *http.Request) {
	kind := r.URL.Query().Get("kind")
	file, err := d.logFile(r.PathValue("name"), kind)
	if err != nil {
		reply(w, nil, err)
		return
	}
	n, _ := strconv.Atoi(r.URL.Query().Get("lines"))
	if n <= 0 || n > 5000 {
		n = 400
	}
	lines, size := tailLines(file, n)
	if kind == "requests" {
		for i, l := range lines {
			lines[i] = requestLine(l)
		}
	}
	reply(w, map[string]any{"file": file, "lines": lines, "size": size}, nil)
}

// handleClearLog empties a site's log.
func (d *Daemon) handleClearLog(w http.ResponseWriter, r *http.Request) {
	file, err := d.logFile(r.PathValue("name"), r.URL.Query().Get("kind"))
	if err != nil {
		reply(w, nil, err)
		return
	}
	if err := os.Truncate(file, 0); err != nil && !os.IsNotExist(err) {
		reply(w, nil, err)
		return
	}
	reply(w, nil, nil)
}

// tailLines reads the last n lines of a file (from its last 1 MB).
func tailLines(file string, n int) ([]string, int64) {
	f, err := os.Open(file)
	if err != nil {
		return []string{}, 0
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil {
		return []string{}, 0
	}
	const max = 1 << 20
	off := st.Size() - max
	if off < 0 {
		off = 0
	}
	if _, err := f.Seek(off, io.SeekStart); err != nil {
		return []string{}, st.Size()
	}
	data, _ := io.ReadAll(f)
	text := strings.TrimRight(string(data), "\n")
	if text == "" {
		return []string{}, st.Size()
	}
	lines := strings.Split(text, "\n")
	if off > 0 && len(lines) > 1 {
		lines = lines[1:] // the first one is cut
	}
	if len(lines) > n {
		lines = lines[len(lines)-n:]
	}
	return lines, st.Size()
}

// requestLine turns a Caddy access log entry into "15:04:05 200 GET /uri 12ms".
func requestLine(l string) string {
	var e struct {
		TS       float64 `json:"ts"`
		Status   int     `json:"status"`
		Duration float64 `json:"duration"`
		Request  struct {
			Method string `json:"method"`
			Host   string `json:"host"`
			URI    string `json:"uri"`
		} `json:"request"`
	}
	if json.Unmarshal([]byte(l), &e) != nil || e.Request.Method == "" {
		return l
	}
	t := time.Unix(int64(e.TS), 0).Format("Jan 02 15:04:05")
	return fmt.Sprintf("%s  %d  %-6s %s  %dms", t, e.Status, e.Request.Method, e.Request.URI, int(e.Duration*1000))
}

// recentErrors counts the PHP errors and warnings in a site's error log from
// the 24 hours before now. Notices and deprecations are left out: WordPress
// plugins write plenty of them and they rarely matter.
func recentErrors(file string, now time.Time) int {
	st, err := os.Stat(file)
	if err != nil || st.Size() == 0 || now.Sub(st.ModTime()) > 24*time.Hour {
		return 0
	}
	lines, _ := tailLines(file, 5000)
	n := 0
	for _, l := range lines {
		if !strings.HasPrefix(l, "[") {
			continue // a stack trace line
		}
		end := strings.IndexByte(l, ']')
		if end < 0 {
			continue
		}
		msg := l[end+1:]
		if !strings.Contains(msg, "PHP Fatal") && !strings.Contains(msg, "PHP Parse") &&
			!strings.Contains(msg, "PHP Warning") && !strings.Contains(msg, "PHP Recoverable") {
			continue
		}
		if t, ok := logTime(l[1:end]); ok && now.Sub(t) > 24*time.Hour {
			continue
		}
		n++
	}
	return n
}

// logTime reads PHP's "07-Dec-2026 10:04:05 UTC" (the zone can be a name
// such as America/Chicago).
func logTime(s string) (time.Time, bool) {
	const layout = "02-Jan-2006 15:04:05"
	if len(s) < len(layout) {
		return time.Time{}, false
	}
	loc := time.UTC
	if zone := strings.TrimSpace(s[len(layout):]); zone != "" && zone != "UTC" {
		if l, err := time.LoadLocation(zone); err == nil {
			loc = l
		}
	}
	t, err := time.ParseInLocation(layout, s[:len(layout)], loc)
	return t, err == nil
}
