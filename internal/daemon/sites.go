package daemon

import (
	"fmt"
	"path/filepath"
	"forgesites/internal/api"
	"forgesites/internal/paths"
	"sort"

	"forgesites/internal/config"
	"forgesites/internal/mariadb"
	"forgesites/internal/php"
	"forgesites/internal/project"
	"forgesites/internal/versions"
	"forgesites/internal/web"
)

// SiteView is a site as the CLI and the app show it.
type SiteView = api.SiteView

// Resolve merges the sites found in the scan folders with the ones recorded
// in config.json. A recorded site with the same name (or path) as a scanned
// folder overrides it.
func Resolve(cfg config.Config, scanned []project.Info, installedPHP []string) []SiteView {
	byName := map[string]config.Site{}
	byPath := map[string]config.Site{}
	for _, s := range cfg.Sites {
		byName[s.Name] = s
		byPath[filepath.Clean(s.Path)] = s
	}

	views := map[string]SiteView{}
	add := func(site config.Site, info project.Info, linked bool) {
		v := SiteView{
			Name: site.Name, Path: info.Path, Kind: info.Kind, Host: info.Host,
			Domains:      append([]string{site.Name + "." + cfg.TLD}, site.Domains...),
			PHP:          versions.PHP(cfg, site, info),
			Node:         versions.Node(cfg, site, info),
			MariaDB:      versions.MariaDB(cfg, site),
			WantsMariaDB: info.MariaDB,
			DB:           site.DB, Secure: site.Secure, Linked: linked, Pantheon: site.Pantheon, Debug: site.Debug, PantheonEnv: site.PantheonEnv,
			MediaProxy: site.MediaProxy, MediaFrom: site.MediaFrom,
		}
		for _, i := range site.WPEngine {
			v.WPEngine = append(v.WPEngine, api.WPEngineLink{Install: i})
		}
		if v.DB == "" {
			v.DB = mariadb.DefaultDBName(site.Name)
		}
		scheme := "http://"
		if v.Secure {
			scheme = "https://"
		}
		v.URL = scheme + v.Domains[0]
		if v.Secure && cfg.Ports.HTTPS != 443 && cfg.Ports.HTTPS != 0 {
			v.URL += fmt.Sprintf(":%d", cfg.Ports.HTTPS)
		} else if !v.Secure && cfg.Ports.HTTP != 80 && cfg.Ports.HTTP != 0 {
			v.URL += fmt.Sprintf(":%d", cfg.Ports.HTTP)
		}
		if !contains(installedPHP, v.PHP.Version) {
			v.Problems = append(v.Problems, "PHP "+v.PHP.Version+" is not installed (forgesites php install "+v.PHP.Version+")")
		}
		v.DBHost = fmt.Sprintf("127.0.0.1:%d", mariadb.Port(v.MariaDB.Version, cfg.MariaDB, cfg.Ports.MariaDB))
		views[v.Name] = v
	}

	for _, info := range scanned {
		if s, ok := byPath[filepath.Clean(info.Path)]; ok {
			add(s, info, true)
			continue
		}
		name := config.Slug(filepath.Base(info.Path))
		if !config.ValidLabel(name) {
			continue
		}
		if _, taken := byName[name]; taken {
			continue // a recorded site uses this name for another folder
		}
		add(config.Site{Name: name, Path: info.Path}, info, false)
	}
	for _, s := range cfg.Sites {
		if _, done := views[s.Name]; !done {
			add(s, project.Inspect(s.Path), true)
		}
	}

	out := make([]SiteView, 0, len(views))
	for _, v := range views {
		out = append(out, v)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}

// WebSites turns site views into web server sites. Sites whose PHP version is
// missing are still served, as static files, so the page says something.
func WebSites(root string, views []SiteView, installedPHP []string) []web.Site {
	var out []web.Site
	for _, v := range views {
		info := project.Inspect(v.Path)
		s := web.Site{
			Name: v.Name, Domains: v.Domains, Secure: v.Secure,
			Root:      filepath.Join(v.Path, info.Docroot),
			WordPress: v.Kind == project.WordPress,
			ErrorLog:  paths.SiteErrorLog(root, v.Name),
			EnvFile:   v.EnvFile,
		}
		if v.MediaProxy {
			s.MediaFrom = v.MediaOrigin
		}
		if v.Multisite {
			s.Subdir = !siteMultisite(v).Subdomain
		}
		if v.Kind != project.Node && contains(installedPHP, v.PHP.Version) {
			s.Socket = php.Socket(root, v.PHP.Version)
		}
		out = append(out, s)
	}
	return out
}

// PHPVersionsInUse lists the PHP versions the sites need that are installed.
func PHPVersionsInUse(views []SiteView, installedPHP []string) []string {
	set := map[string]bool{}
	for _, v := range views {
		if v.Kind != project.Node && contains(installedPHP, v.PHP.Version) {
			set[v.PHP.Version] = true
		}
	}
	out := make([]string, 0, len(set))
	for v := range set {
		out = append(out, v)
	}
	sort.Strings(out)
	return out
}

func contains(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}

// MariaDBVersionsInUse lists the shared MariaDB version plus every version a
// site was moved to, shared first. With no shared version yet, the list
// starts with the site versions.
func MariaDBVersionsInUse(cfg config.Config, views []SiteView) []string {
	var out []string
	seen := map[string]bool{"": true}
	if cfg.MariaDB != "" {
		out = append(out, cfg.MariaDB)
		seen[cfg.MariaDB] = true
	}
	for _, v := range views {
		if ver := v.MariaDB.Version; ver != "" && !seen[ver] {
			seen[ver] = true
			out = append(out, ver)
		}
	}
	if len(out) > 1 {
		sort.Slice(out[1:], func(i, j int) bool { return php.Less(out[1+i], out[1+j]) })
	}
	return out
}
