package php

import (
	"os/exec"
	"regexp"
	"sort"
	"strings"
)

// Ext is one PHP extension package from the ondrej PPA, e.g. php8.2-redis.
type Ext struct {
	Name      string // "redis"
	Package   string // "php8.2-redis"
	Installed bool
}

// notExtensions are phpX.Y-* packages that aren't extensions you add.
var notExtensions = map[string]bool{"cli": true, "fpm": true, "common": true, "cgi": true, "dev": true,
	"phpdbg": true, "dbg": true, "embed": true, "json": true, "xmlrpc-dbgsym": true}

var extName = regexp.MustCompile(`^[a-z0-9][a-z0-9_.+-]{0,40}$`)

// ValidExt reports whether name is a safe extension name.
func ValidExt(name string) bool { return extName.MatchString(name) }

// Extensions lists the extension packages apt knows for a version, with
// the installed ones marked.
func Extensions(version string) ([]Ext, error) {
	prefix := "php" + version + "-"
	installed := map[string]bool{}
	out, _ := exec.Command("dpkg-query", "-W", "-f", "${Package}\t${db:Status-Status}\n", prefix+"*").Output()
	for _, l := range strings.Split(string(out), "\n") {
		if pkg, st, ok := strings.Cut(l, "\t"); ok && st == "installed" {
			installed[pkg] = true
		}
	}
	all, err := exec.Command("apt-cache", "pkgnames", prefix).Output()
	if err != nil {
		return nil, err
	}
	seen := map[string]bool{}
	var exts []Ext
	for _, pkg := range append(strings.Fields(string(all)), keys(installed)...) {
		name := strings.TrimPrefix(pkg, prefix)
		if seen[pkg] || !strings.HasPrefix(pkg, prefix) || notExtensions[name] || strings.HasSuffix(name, "-dbgsym") || !ValidExt(name) {
			continue
		}
		seen[pkg] = true
		exts = append(exts, Ext{Name: name, Package: pkg, Installed: installed[pkg]})
	}
	sort.Slice(exts, func(i, j int) bool { return exts[i].Name < exts[j].Name })
	return exts, nil
}

func keys(m map[string]bool) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	return out
}
