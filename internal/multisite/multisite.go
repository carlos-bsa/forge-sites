// Package multisite knows what ForgeSites needs about WordPress multisite
// networks (subdomain ones): reading wp-config.php, and turning the network's
// domains into the site's .test domain and back.
//
// A subsite on a subdomain of the network keeps its subdomain
// (es.sandridge.com -> es.sandridge.test); a subsite with a domain of its own
// becomes a subdomain named after that domain's first label
// (brand.com -> brand.sandridge.test), so the site's *.domain.test wildcard
// serves every subsite with no setup.
package multisite

import (
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

// Config is what wp-config.php says about the network.
type Config struct {
	Multisite bool
	Subdomain bool   // SUBDOMAIN_INSTALL true
	Domain    string // DOMAIN_CURRENT_SITE when it is a plain string, "" when computed
	Prefix    string // $table_prefix, "wp_" when not found
}

var (
	multisiteRe = regexp.MustCompile(`(?i)define\s*\(\s*['"]MULTISITE['"]\s*,\s*(true|1)\s*\)`)
	subdomainRe = regexp.MustCompile(`(?i)define\s*\(\s*['"]SUBDOMAIN_INSTALL['"]\s*,\s*(true|1)\s*\)`)
	domainRe    = regexp.MustCompile(`define\s*\(\s*['"]DOMAIN_CURRENT_SITE['"]\s*,\s*['"]([^'"]+)['"]\s*\)`)
	prefixRe    = regexp.MustCompile(`\$table_prefix\s*=\s*['"]([A-Za-z0-9_]+)['"]`)
	domainOK    = regexp.MustCompile(`^[A-Za-z0-9.-]+$`)
)

// Read reads wp-config.php in dir, or in the folder above it.
func Read(dir string) Config {
	c := Config{Prefix: "wp_"}
	for _, d := range []string{dir, filepath.Dir(dir)} {
		data, err := os.ReadFile(filepath.Join(d, "wp-config.php"))
		if err != nil {
			continue
		}
		text := stripComments(string(data))
		c.Multisite = multisiteRe.MatchString(text)
		c.Subdomain = subdomainRe.MatchString(text)
		if m := domainRe.FindStringSubmatch(text); m != nil {
			c.Domain = m[1]
		}
		if m := prefixRe.FindStringSubmatch(text); m != nil {
			c.Prefix = m[1]
		}
		break
	}
	return c
}

var commentRe = regexp.MustCompile(`(?m)^\s*(//|#).*$|/\*[\s\S]*?\*/`)

func stripComments(s string) string { return commentRe.ReplaceAllString(s, "") }

// ValidDomain reports whether a domain is safe to put in SQL and commands.
func ValidDomain(d string) bool { return d != "" && len(d) < 254 && domainOK.MatchString(d) }

// ToLocal maps one of the network's domains to the local site's domain.
func ToLocal(domain, main, local string) string {
	domain, main = strings.ToLower(domain), strings.ToLower(main)
	bare := strings.TrimPrefix(main, "www.")
	switch {
	case domain == main || domain == bare || domain == "www."+bare:
		return local
	case strings.HasSuffix(domain, "."+bare):
		return strings.TrimSuffix(domain, "."+bare) + "." + local
	}
	label, _, _ := strings.Cut(strings.TrimPrefix(domain, "www."), ".")
	return label + "." + local
}

// ToRemote maps a local domain to the target environment's domain.
func ToRemote(domain, local, target string) string {
	if domain == local {
		return target
	}
	if sub, ok := strings.CutSuffix(domain, "."+local); ok {
		return sub + "." + target
	}
	return domain
}

// Pairs maps each domain with fn, dropping unchanged and invalid ones,
// longest first so a longer domain is replaced before a shorter one it
// contains.
func Pairs(domains []string, fn func(string) string) [][2]string {
	seen := map[string]bool{}
	var out [][2]string
	for _, d := range domains {
		n := fn(d)
		if seen[d] || n == d || !ValidDomain(d) || !ValidDomain(n) {
			continue
		}
		seen[d] = true
		out = append(out, [2]string{d, n})
	}
	sort.SliceStable(out, func(a, b int) bool { return len(out[a][0]) > len(out[b][0]) })
	return out
}

// DomainSQL updates the network's tables (prefix + "site" and "blogs") from
// old to new domains. Domains are checked with ValidDomain first.
func DomainSQL(prefix string, pairs [][2]string) string {
	var b strings.Builder
	for _, p := range pairs {
		b.WriteString("UPDATE `" + prefix + "blogs` SET domain='" + p[1] + "' WHERE domain='" + p[0] + "';")
		b.WriteString("UPDATE `" + prefix + "site` SET domain='" + p[1] + "' WHERE domain='" + p[0] + "';")
	}
	return b.String()
}

// ValidPrefix reports whether a table prefix is safe in SQL.
func ValidPrefix(p string) bool { return regexp.MustCompile(`^[A-Za-z0-9_]{1,64}$`).MatchString(p) }
