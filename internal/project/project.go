// Package project looks at a project folder: what kind of site it is, where
// its document root is, and which PHP, Node and MariaDB versions it asks for.
package project

import (
	"bufio"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

// Kind of project.
type Kind string

const (
	WordPress Kind = "wordpress"
	PHP       Kind = "php"
	Node      Kind = "node"
	Unknown   Kind = "unknown"
)

// Host the project deploys to, read from files in the project.
type Host string

const (
	Pantheon Host = "pantheon"
	WPEngine Host = "wpengine"
	NoHost   Host = ""
)

// Info is what ForgeSites learns from a folder without changing it.
type Info struct {
	Path    string
	Kind    Kind
	Host    Host
	Docroot string // relative to Path, "" = the folder itself

	PHP        string // pinned PHP version, "" = none
	PHPSource  string // file it came from
	Node       string // pinned Node major, "" = none
	NodeSource string
	MariaDB    string // pinned MariaDB version (pantheon.yml database.version)
}

// Inspect reads dir.
func Inspect(dir string) Info {
	info := Info{Path: dir, Kind: Unknown}
	info.Docroot = docroot(dir)
	web := filepath.Join(dir, info.Docroot)

	switch {
	case exists(filepath.Join(web, "wp-config.php")), exists(filepath.Join(web, "wp-load.php")),
		exists(filepath.Join(web, "wp", "wp-load.php")):
		info.Kind = WordPress
	case exists(filepath.Join(web, "index.php")), exists(filepath.Join(dir, "composer.json")):
		info.Kind = PHP
	case exists(filepath.Join(dir, "package.json")):
		info.Kind = Node
	}

	if exists(filepath.Join(dir, "pantheon.yml")) || exists(filepath.Join(dir, "pantheon.upstream.yml")) {
		info.Host = Pantheon
	} else if exists(filepath.Join(dir, ".wpengine")) || hasWPEngineRemote(dir) {
		info.Host = WPEngine
	}

	info.PHP, info.PHPSource = pinnedPHP(dir)
	info.Node, info.NodeSource = pinnedNode(dir)
	info.MariaDB = pantheonDB(dir)
	return info
}

// docroot follows Pantheon's web_docroot and the common layouts.
func docroot(dir string) string {
	for _, f := range []string{"pantheon.yml", "pantheon.upstream.yml"} {
		if v := yamlValue(filepath.Join(dir, f), "web_docroot"); v == "true" {
			return "web"
		}
	}
	for _, d := range []string{"web", "public", "public_html"} {
		if exists(filepath.Join(dir, d, "index.php")) {
			return d
		}
	}
	return ""
}

// pinnedPHP: pantheon.yml wins over pantheon.upstream.yml (Pantheon's own rule),
// then .forgesites.
func pinnedPHP(dir string) (string, string) {
	for _, f := range []string{"pantheon.yml", "pantheon.upstream.yml"} {
		if v := yamlValue(filepath.Join(dir, f), "php_version"); v != "" {
			return v, f
		}
	}
	if v := keyValue(filepath.Join(dir, ".forgesites"), "php"); v != "" {
		return v, ".forgesites"
	}
	return "", ""
}

func pinnedNode(dir string) (string, string) {
	if v := keyValue(filepath.Join(dir, ".forgesites"), "node"); v != "" {
		return v, ".forgesites"
	}
	for _, f := range []string{".nvmrc", ".node-version"} {
		data, err := os.ReadFile(filepath.Join(dir, f))
		if err != nil {
			continue
		}
		if m := nodeVersion.FindStringSubmatch(strings.TrimSpace(string(data))); m != nil {
			return m[1], f
		}
	}
	return "", ""
}

var nodeVersion = regexp.MustCompile(`^v?(\d+)(\.\d+)*$`)

// pantheonDB reads `database:\n  version: 10.6` from pantheon.yml.
func pantheonDB(dir string) string {
	for _, f := range []string{"pantheon.yml", "pantheon.upstream.yml"} {
		lines, err := readLines(filepath.Join(dir, f))
		if err != nil {
			continue
		}
		in := false
		for _, l := range lines {
			t := strings.TrimSpace(stripComment(l))
			if t == "" {
				continue
			}
			if !strings.HasPrefix(l, " ") && !strings.HasPrefix(l, "\t") {
				in = t == "database:"
				continue
			}
			if in {
				if k, v, ok := strings.Cut(t, ":"); ok && strings.TrimSpace(k) == "version" {
					return unquote(strings.TrimSpace(v))
				}
			}
		}
	}
	return ""
}

// yamlValue reads a top-level `key: value` line. Enough for pantheon.yml's flat keys.
func yamlValue(path, key string) string {
	lines, err := readLines(path)
	if err != nil {
		return ""
	}
	for _, l := range lines {
		if strings.HasPrefix(l, " ") || strings.HasPrefix(l, "\t") {
			continue
		}
		if k, v, ok := strings.Cut(stripComment(l), ":"); ok && strings.TrimSpace(k) == key {
			return unquote(strings.TrimSpace(v))
		}
	}
	return ""
}

// keyValue reads `key=value` lines with # comments.
func keyValue(path, key string) string {
	lines, err := readLines(path)
	if err != nil {
		return ""
	}
	for _, l := range lines {
		if k, v, ok := strings.Cut(stripComment(l), "="); ok && strings.TrimSpace(k) == key {
			return strings.TrimSpace(v)
		}
	}
	return ""
}

func hasWPEngineRemote(dir string) bool {
	lines, err := readLines(filepath.Join(dir, ".git", "config"))
	if err != nil {
		return false
	}
	for _, l := range lines {
		if strings.Contains(l, "git.wpengine.com") {
			return true
		}
	}
	return false
}

func stripComment(l string) string {
	if i := strings.Index(l, "#"); i >= 0 {
		return l[:i]
	}
	return l
}

func unquote(s string) string { return strings.Trim(s, `"'`) }

func readLines(path string) ([]string, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	var out []string
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		out = append(out, sc.Text())
	}
	return out, sc.Err()
}

func exists(p string) bool {
	_, err := os.Stat(p)
	return err == nil
}

// Scan lists the project folders directly under each of roots, sorted by path.
// Hidden folders and folders without any project marker are skipped.
func Scan(roots []string) []Info {
	var out []Info
	for _, root := range roots {
		entries, err := os.ReadDir(root)
		if err != nil {
			continue
		}
		for _, e := range entries {
			if !e.IsDir() || strings.HasPrefix(e.Name(), ".") {
				continue
			}
			info := Inspect(filepath.Join(root, e.Name()))
			if info.Kind == Unknown {
				continue
			}
			out = append(out, info)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Path < out[j].Path })
	return out
}
