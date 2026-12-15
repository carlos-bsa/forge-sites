package main

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"strings"
	"time"

	"forgesites/internal/api"
	"forgesites/internal/client"
	"forgesites/internal/mcp"
)

const mcpInstructions = `ForgeSites serves the user's local WordPress and PHP sites in WSL (nginx-free: Caddy, PHP-FPM per version, one MariaDB, Mailpit for mail). Use list_sites first: it gives each site's URL, folder, PHP version, database and login. When a page errors or shows a white screen, read site_logs (kind php) before guessing; switch WordPress debug mode on with set_wp_debug for notices. Email the sites send never leaves the computer: read it with list_mail and read_mail. Take a snapshot before risky database work. Pantheon pulls replace the local database (ForgeSites saves a snapshot first). ForgeSites never pushes to Pantheon from here.`

// mcpCmd runs ForgeSites' MCP server on stdin/stdout.
func mcpCmd(root string) error {
	self, err := os.Executable()
	if err != nil {
		return err
	}
	// runSelf runs a forgesites command and returns what it printed.
	runSelf := func(dir string, args ...string) (string, error) {
		cmd := exec.Command(self, args...)
		cmd.Dir = dir
		cmd.Stdin = nil
		out, err := cmd.CombinedOutput()
		return strings.TrimSpace(string(out)), err
	}
	apiGet := func(path string, v any) error {
		c, err := client.Local(root)
		if err != nil {
			return err
		}
		return c.Do("GET", path, nil, v)
	}
	apiPost := func(path string, body any) error {
		c, err := client.Local(root)
		if err != nil {
			return err
		}
		return c.Do("POST", path, body, nil)
	}
	asJSON := func(v any) (string, error) {
		out, err := json.MarshalIndent(v, "", "  ")
		return string(out), err
	}
	findSite := func(name string) (api.SiteView, error) {
		var views []api.SiteView
		if err := apiGet("/v1/sites", &views); err != nil {
			return api.SiteView{}, err
		}
		for _, v := range views {
			if v.Name == name {
				return v, nil
			}
		}
		return api.SiteView{}, fmt.Errorf("no site called %q; list_sites shows them", name)
	}
	mailBase := func() (string, error) {
		var st api.Status
		if err := apiGet("/v1/status", &st); err != nil {
			return "", err
		}
		if !st.Mail.Running || st.Mail.UIPort == 0 {
			return "", fmt.Errorf("Mailpit isn't running")
		}
		return fmt.Sprintf("http://127.0.0.1:%d", st.Mail.UIPort), nil
	}
	httpJSON := func(url string, v any) error {
		c := &http.Client{Timeout: 10 * time.Second}
		resp, err := c.Get(url)
		if err != nil {
			return err
		}
		defer resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			body, _ := io.ReadAll(io.LimitReader(resp.Body, 300))
			return fmt.Errorf("%s: %s", resp.Status, body)
		}
		return json.NewDecoder(resp.Body).Decode(v)
	}
	site := mcp.Param{Type: "string", Description: "The ForgeSites site's name (from list_sites), e.g. acme", Required: true}

	s := &mcp.Server{Name: "forgesites", Version: api.Version, Instructions: mcpInstructions, Tools: []mcp.Tool{
		{
			Name:        "list_sites",
			Description: "List the local sites: name, URL, folder, kind, PHP and Node versions, database name, host and login, linked Pantheon site, and any problems.",
			Run: func(map[string]any) (string, error) {
				var views []api.SiteView
				if err := apiGet("/v1/sites", &views); err != nil {
					return "", err
				}
				var st api.Status
				_ = apiGet("/v1/status", &st)
				type row struct {
					Name, URL, Path, Kind, Host, PHP, Node, DB, DBHost, DBUser, DBPassword, Pantheon string
					Domains                                                                          []string
					Debug                                                                            bool
					Problems                                                                         []string `json:",omitempty"`
				}
				var rows []row
				for _, v := range views {
					rows = append(rows, row{Name: v.Name, URL: v.URL, Path: v.Path, Kind: string(v.Kind), Host: string(v.Host),
						PHP: v.PHP.Version + " (" + v.PHP.Source + ")", Node: nodeText(v),
						DB: v.DB, DBHost: v.DBHost, DBUser: st.DBUser, DBPassword: st.DBPassword, Pantheon: v.Pantheon,
						Domains: v.Domains, Debug: v.Debug, Problems: v.Problems})
				}
				return asJSON(rows)
			},
		},
		{
			Name:        "forgesites_status",
			Description: "ForgeSites' own state: version, running services (PHP-FPM, MariaDB, Mailpit), installed PHP versions, the shared MariaDB, Mailpit's inbox address and the last error.",
			Run: func(map[string]any) (string, error) {
				var st api.Status
				if err := apiGet("/v1/status", &st); err != nil {
					return "", err
				}
				st.DBPassword = ""
				return asJSON(st)
			},
		},
		{
			Name:        "site_logs",
			Description: "The end of a site's PHP error log (kind php: PHP errors, warnings, and WordPress's debug log) or its request log (kind requests: time, status, method, path, duration).",
			Params: map[string]mcp.Param{
				"site":  site,
				"kind":  {Type: "string", Description: "php (default) or requests", Enum: []string{"php", "requests"}},
				"lines": {Type: "integer", Description: "How many lines from the end (default 100)"},
			},
			Run: func(a map[string]any) (string, error) {
				kind := mcp.Str(a, "kind")
				if kind == "" {
					kind = "php"
				}
				var res struct {
					File  string   `json:"file"`
					Lines []string `json:"lines"`
				}
				path := fmt.Sprintf("/v1/sites/%s/logs?kind=%s&lines=%d", mcp.Str(a, "site"), kind, mcp.Int(a, "lines", 100))
				if err := apiGet(path, &res); err != nil {
					return "", err
				}
				if len(res.Lines) == 0 {
					return "The log is empty (" + res.File + ").", nil
				}
				return res.File + ":\n" + strings.Join(res.Lines, "\n"), nil
			},
		},
		{
			Name:        "clear_site_log",
			Description: "Empty a site's PHP error log or request log, e.g. before reproducing a problem.",
			Params:      map[string]mcp.Param{"site": site, "kind": {Type: "string", Description: "php (default) or requests", Enum: []string{"php", "requests"}}},
			Run: func(a map[string]any) (string, error) {
				kind := mcp.Str(a, "kind")
				if kind == "" {
					kind = "php"
				}
				return "Cleared.", apiPost("/v1/sites/"+mcp.Str(a, "site")+"/logs/clear?kind="+kind, nil)
			},
		},
		{
			Name:        "set_wp_debug",
			Description: "Switch a WordPress site's debug mode on or off. On sets WP_DEBUG and WP_DEBUG_LOG in its local config (wp-config-local.php), so notices and warnings go to site_logs instead of the page.",
			Params:      map[string]mcp.Param{"site": site, "on": {Type: "boolean", Description: "true to switch on", Required: true}},
			Run: func(a map[string]any) (string, error) {
				return "Debug mode set.", apiPost("/v1/sites/"+mcp.Str(a, "site")+"/debug", map[string]bool{"on": mcp.Bool(a, "on")})
			},
		},
		{
			Name:        "set_php_version",
			Description: "Pin a site to a PHP version (one from forgesites_status), or pass an empty version to follow the project again (pantheon.yml, composer.json, the default).",
			Params:      map[string]mcp.Param{"site": site, "version": {Type: "string", Description: "e.g. 8.2, or empty for automatic", Required: true}},
			Run: func(a map[string]any) (string, error) {
				return "PHP version set.", apiPost("/v1/sites/"+mcp.Str(a, "site")+"/php", map[string]string{"version": mcp.Str(a, "version")})
			},
		},
		{
			Name:        "list_mail",
			Description: "The newest emails the sites sent (caught by Mailpit; none leave the computer): id, time, from, to, subject.",
			Params:      map[string]mcp.Param{"limit": {Type: "integer", Description: "How many (default 20)"}},
			Run: func(a map[string]any) (string, error) {
				base, err := mailBase()
				if err != nil {
					return "", err
				}
				var res struct {
					Messages []struct {
						ID      string `json:"ID"`
						Created string `json:"Created"`
						Subject string `json:"Subject"`
						From    struct {
							Address string `json:"Address"`
						} `json:"From"`
						To []struct {
							Address string `json:"Address"`
						} `json:"To"`
					} `json:"messages"`
				}
				if err := httpJSON(fmt.Sprintf("%s/api/v1/messages?limit=%d", base, mcp.Int(a, "limit", 20)), &res); err != nil {
					return "", err
				}
				if len(res.Messages) == 0 {
					return "No mail.", nil
				}
				var b strings.Builder
				for _, m := range res.Messages {
					var to []string
					for _, t := range m.To {
						to = append(to, t.Address)
					}
					fmt.Fprintf(&b, "%s  %s  from %s to %s: %s\n", m.ID, m.Created, m.From.Address, strings.Join(to, ", "), m.Subject)
				}
				return b.String(), nil
			},
		},
		{
			Name:        "read_mail",
			Description: "Read one caught email (id from list_mail): headers and the text body (or the HTML when there is no text).",
			Params:      map[string]mcp.Param{"id": {Type: "string", Description: "The message id", Required: true}},
			Run: func(a map[string]any) (string, error) {
				base, err := mailBase()
				if err != nil {
					return "", err
				}
				var m struct {
					Subject string `json:"Subject"`
					Date    string `json:"Date"`
					Text    string `json:"Text"`
					HTML    string `json:"HTML"`
					From    struct {
						Address string `json:"Address"`
					} `json:"From"`
				}
				if err := httpJSON(base+"/api/v1/message/"+mcp.Str(a, "id"), &m); err != nil {
					return "", err
				}
				body := m.Text
				if strings.TrimSpace(body) == "" {
					body = m.HTML
				}
				return fmt.Sprintf("From: %s\nDate: %s\nSubject: %s\n\n%s", m.From.Address, m.Date, m.Subject, body), nil
			},
		},
		{
			Name:        "list_snapshots",
			Description: "A site's saved database snapshots, newest first.",
			Params:      map[string]mcp.Param{"site": site},
			Run:         func(a map[string]any) (string, error) { return runSelf("", "snapshot", "list", mcp.Str(a, "site")) },
		},
		{
			Name:        "take_snapshot",
			Description: "Save a snapshot of a site's database now (do this before risky changes).",
			Params:      map[string]mcp.Param{"site": site, "label": {Type: "string", Description: "Optional short name"}},
			Run: func(a map[string]any) (string, error) {
				return runSelf("", "snapshot", "take", mcp.Str(a, "site"), mcp.Str(a, "label"))
			},
		},
		{
			Name:        "restore_snapshot",
			Description: "Replace a site's database with a snapshot (file name from list_snapshots).",
			Params:      map[string]mcp.Param{"site": site, "file": {Type: "string", Description: "Snapshot file name", Required: true}},
			Run: func(a map[string]any) (string, error) {
				return runSelf("", "snapshot", "restore", mcp.Str(a, "site"), mcp.Str(a, "file"))
			},
		},
		{
			Name:        "run_wp_cli",
			Description: "Run wp-cli in a WordPress site's folder with the site's PHP, e.g. args [\"plugin\", \"list\"] or [\"option\", \"get\", \"home\"].",
			Params:      map[string]mcp.Param{"site": site, "args": {Type: "array", Description: "wp-cli arguments, without the leading wp", Required: true}},
			Run: func(a map[string]any) (string, error) {
				v, err := findSite(mcp.Str(a, "site"))
				if err != nil {
					return "", err
				}
				return runSelf(v.Path, append([]string{"wp"}, mcp.Strs(a, "args")...)...)
			},
		},
		{
			Name:        "pantheon_pull",
			Description: "Pull a linked site's database and/or files from a Pantheon environment (dev, test, live or a multidev). Replaces the local database; ForgeSites saves a snapshot first. Takes minutes.",
			Params: map[string]mcp.Param{
				"site":  site,
				"env":   {Type: "string", Description: "Pantheon environment", Required: true},
				"db":    {Type: "boolean", Description: "Pull the database"},
				"files": {Type: "boolean", Description: "Pull the uploaded files"},
			},
			Run: func(a map[string]any) (string, error) {
				args := []string{"pantheon", "pull", mcp.Str(a, "site"), "--from", mcp.Str(a, "env")}
				if mcp.Bool(a, "db") {
					args = append(args, "--db")
				}
				if mcp.Bool(a, "files") {
					args = append(args, "--files")
				}
				return runSelf("", args...)
			},
		},
		{
			Name:        "run_terminus",
			Description: "Run a Terminus (Pantheon CLI) command, e.g. [\"site:list\"], [\"env:info\", \"acme.dev\"], [\"backup:list\", \"acme.live\"]. Prefer read-only commands; never wipe or deploy without the user asking.",
			Params:      map[string]mcp.Param{"args": {Type: "array", Description: "Terminus arguments", Required: true}},
			Run: func(a map[string]any) (string, error) {
				return runSelf("", append(append([]string{"terminus"}, mcp.Strs(a, "args")...), "--no-interaction")...)
			},
		},
		{
			Name:        "node_versions",
			Description: "nvm's installed Node versions and the default.",
			Run:         func(map[string]any) (string, error) { return runSelf("", "node", "status") },
		},
	}}
	return s.Serve(os.Stdin, os.Stdout)
}

func nodeText(v api.SiteView) string {
	if v.Node.Version == "" {
		return ""
	}
	return v.Node.Version + " (" + v.Node.Source + ")"
}
