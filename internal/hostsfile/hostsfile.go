// Package hostsfile keeps a managed block in a hosts file. The Windows helper
// uses it as the fallback when the NRPT rule can't be used (for example when
// another program holds port 53).
//
// Only names under the TLD may go in, and they always point at 127.0.0.1, so
// a file of site names written by the user can't redirect anything else.
package hostsfile

import (
	"regexp"
	"sort"
	"strings"
)

const (
	begin = "# BEGIN ForgeSites (managed, do not edit)"
	end   = "# END ForgeSites"
	// The block's markers before the rename; Apply replaces that block too.
	oldBegin = "# BEGIN SiteMan (managed, do not edit)"
	oldEnd   = "# END SiteMan"
)

var label = regexp.MustCompile(`^[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?$`)

// Valid reports whether name is a hostname under tld, such as "acme.test" or
// "www.acme.test".
func Valid(name, tld string) bool {
	name = strings.ToLower(strings.TrimSpace(name))
	if !strings.HasSuffix(name, "."+tld) || len(name) > 253 {
		return false
	}
	parts := strings.Split(strings.TrimSuffix(name, "."+tld), ".")
	for _, p := range parts {
		if !label.MatchString(p) {
			return false
		}
	}
	return true
}

// Names parses a list of names (one per line, # comments), keeping only
// valid ones, sorted and without duplicates.
func Names(list, tld string) []string {
	seen := map[string]bool{}
	var out []string
	for _, l := range strings.Split(list, "\n") {
		l = strings.ToLower(strings.TrimSpace(l))
		if i := strings.Index(l, "#"); i >= 0 {
			l = strings.TrimSpace(l[:i])
		}
		if l != "" && Valid(l, tld) && !seen[l] {
			seen[l] = true
			out = append(out, l)
		}
	}
	sort.Strings(out)
	return out
}

// Apply returns hosts with the ForgeSites block replaced by one for names (or
// removed when names is empty). Line endings follow the original file.
func Apply(hosts string, names []string) string {
	nl := "\n"
	if strings.Contains(hosts, "\r\n") {
		nl = "\r\n"
	}
	lines := strings.Split(strings.ReplaceAll(hosts, "\r\n", "\n"), "\n")
	var kept []string
	in := false
	for _, l := range lines {
		switch {
		case strings.TrimSpace(l) == begin || strings.TrimSpace(l) == oldBegin:
			in = true
		case (strings.TrimSpace(l) == end || strings.TrimSpace(l) == oldEnd) && in:
			in = false
		case !in:
			kept = append(kept, l)
		}
	}
	for len(kept) > 0 && strings.TrimSpace(kept[len(kept)-1]) == "" {
		kept = kept[:len(kept)-1]
	}
	if len(names) > 0 {
		kept = append(kept, "", begin)
		for _, n := range names {
			kept = append(kept, "127.0.0.1 "+n)
		}
		kept = append(kept, end)
	}
	return strings.Join(kept, nl) + nl
}
