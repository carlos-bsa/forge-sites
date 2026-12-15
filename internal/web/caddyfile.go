// Package web builds and runs the embedded Caddy server.
//
// The config is written as a Caddyfile (readable, and easy to show in the
// app), adapted to JSON in-process and loaded with caddy.Load. Nothing is
// written to /etc.
package web

import (
	"fmt"
	"net/url"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

// Site is what the web server needs to know about one site.
type Site struct {
	Name      string   // "acme"
	Domains   []string // full names, the first is the main one: acme.test, extra.test
	Root      string   // absolute document root
	Socket    string   // PHP-FPM socket; "" serves static files only
	Secure    bool
	WordPress bool
	ErrorLog  string // the site's own PHP error log, "" = PHP's default
	EnvFile   string // PHP file setting the site's environment variables (auto_prepend_file), "" = none
	// Subdir is a WordPress multisite network with subsites in
	// subdirectories (/es/): their wp-admin, wp-content, wp-includes and
	// .php files are the main site's, as WordPress's own .htaccess rules do.
	Subdir bool
	// MediaFrom is an origin ("https://example.com") that uploads missing
	// here are fetched from, so a site works with only its database pulled.
	MediaFrom string
}

// Options for the whole server.
type Options struct {
	HTTPPort, HTTPSPort int
	Storage             string // Caddy's data folder (local CA, certificates)
	LogDir              string
	MailUI              int      // Mailpit's web UI port, 0 = no mailpit route
	TLD                 string   // "test"
	Adminer             *Adminer // db.<tld>, nil = not served
}

// Adminer is the database tool's route (see internal/adminer).
type Adminer struct {
	Host   string // "db.test"
	Root   string // its folder (index.php, adminer.php)
	Socket string // a PHP-FPM socket
}

// Caddyfile renders the config for sites. Output is deterministic.
func Caddyfile(opts Options, sites []Site) string {
	var b strings.Builder
	fmt.Fprintf(&b, `# Managed by ForgeSites. Regenerated whenever a site changes.
{
	admin off
	http_port %d
	https_port %d
	local_certs
	skip_install_trust
	storage file_system %s
	persist_config off
}
`, opts.HTTPPort, opts.HTTPSPort, quote(opts.Storage))

	sorted := append([]Site(nil), sites...)
	sort.Slice(sorted, func(i, j int) bool { return sorted[i].Name < sorted[j].Name })
	for _, s := range sorted {
		b.WriteString("\n")
		writeSite(&b, opts, s)
	}

	if opts.MailUI > 0 {
		fmt.Fprintf(&b, "\nhttp://mailpit.%s, https://mailpit.%s {\n\treverse_proxy 127.0.0.1:%d\n}\n", opts.TLD, opts.TLD, opts.MailUI)
	}

	if a := opts.Adminer; a != nil {
		// Adminer logs in by itself, so only this computer may reach it:
		// localhost, and WSL's NAT addresses for Windows.
		fmt.Fprintf(&b, "\nhttp://%s, https://%s {\n\t@outside not remote_ip 127.0.0.0/8 ::1 172.16.0.0/12\n\trespond @outside \"Adminer only answers on this computer.\" 403\n\troot * %s\n\tphp_fastcgi unix/%s\n\tfile_server\n}\n",
			a.Host, a.Host, quote(a.Root), a.Socket)
	}

	// Anything else on .test gets a clear page instead of a connection error.
	fmt.Fprintf(&b, "\nhttp://*.%s {\n\trespond \"No ForgeSites site answers {host}. Add it in ForgeSites.\" 404\n}\n", opts.TLD)
	return b.String()
}

func writeSite(b *strings.Builder, opts Options, s Site) {
	scheme := "http://"
	if s.Secure {
		scheme = "https://"
	}
	var addrs []string
	for _, d := range s.Domains {
		addrs = append(addrs, scheme+d)
		if d == s.Domains[0] {
			addrs = append(addrs, scheme+"*."+d) // subdomains of the main domain
		}
	}
	fmt.Fprintf(b, "# site: %s\n%s {\n", s.Name, strings.Join(addrs, ", "))
	if s.Secure {
		b.WriteString("\ttls internal\n")
	}
	fmt.Fprintf(b, "\troot * %s\n", quote(s.Root))
	b.WriteString("\tencode zstd gzip\n")
	if opts.LogDir != "" {
		fmt.Fprintf(b, "\tlog {\n\t\toutput file %s\n\t}\n", quote(filepath.Join(opts.LogDir, "site-"+s.Name+".log")))
	}
	// Never serve secrets or VCS data.
	b.WriteString("\t@hidden path /.git/* /.env /.env.* /*.sql /*.sql.gz\n\trespond @hidden 404\n")
	if s.WordPress {
		b.WriteString("\t@wpconfig path /wp-config.php /wp-config-local.php\n\trespond @wpconfig 404\n")
		b.WriteString("\t@uploadsphp path_regexp ^/wp-content/uploads/.*\\.php$\n\trespond @uploadsphp 403\n")
	}
	if s.Subdir {
		// WordPress's subdirectory multisite rules: /es/wp-admin -> /es/wp-admin/,
		// and /es/wp-admin/..., /es/wp-content/..., /es/wp-includes/... and
		// /es/x.php are served from the main site's files (when no such file
		// exists itself). Everything else falls through to index.php.
		b.WriteString("\t@msadmin {\n\t\tnot file\n\t\tpath_regexp ^/[_0-9a-zA-Z-]+/wp-admin$\n\t}\n\tredir @msadmin {path}/ 301\n")
		b.WriteString("\t@msdir {\n\t\tnot file\n\t\tpath_regexp msdir ^/[_0-9a-zA-Z-]+(/wp-(?:admin|content|includes)(?:/.*)?|/[^/]+\\.php)$\n\t}\n\trewrite @msdir {re.msdir.1}\n")
	}
	if s.MediaFrom != "" {
		// Uploads that aren't on disk come from the live site (never PHP).
		fmt.Fprintf(b, "\t@remotemedia {\n\t\tpath /wp-content/uploads/*\n\t\tnot path *.php\n\t\tnot file\n\t}\n")
		fmt.Fprintf(b, "\treverse_proxy @remotemedia %s {\n\t\theader_up Host {upstream_hostport}\n\t\theader_up -Cookie\n\t\theader_down -Set-Cookie\n\t}\n", s.MediaFrom)
	}
	if s.Socket != "" {
		// PHP_VALUE gives each site its own error log and environment
		// variables; the pool is shared.
		var vals []string
		if s.ErrorLog != "" {
			vals = append(vals, "log_errors=On", "error_log="+s.ErrorLog)
		}
		if s.EnvFile != "" {
			vals = append(vals, "auto_prepend_file="+s.EnvFile)
		}
		if len(vals) > 0 {
			fmt.Fprintf(b, "\tphp_fastcgi unix/%s {\n\t\tenv PHP_VALUE `%s`\n\t}\n", s.Socket, strings.Join(vals, "\n"))
		} else {
			fmt.Fprintf(b, "\tphp_fastcgi unix/%s\n", s.Socket)
		}
	}
	b.WriteString("\tfile_server\n}\n")
	if s.Secure {
		// Plain HTTP would otherwise hit the *.tld catch-all; send it to HTTPS.
		var plain []string
		for _, a := range addrs {
			plain = append(plain, "http://"+strings.TrimPrefix(a, "https://"))
		}
		target := "https://{host}{uri}"
		if opts.HTTPSPort != 443 {
			target = fmt.Sprintf("https://{host}:%d{uri}", opts.HTTPSPort)
		}
		fmt.Fprintf(b, "%s {\n\tredir %s 308\n}\n", strings.Join(plain, ", "), target)
	}
}

// quote wraps a value in double quotes when it has spaces or quotes.
func quote(s string) string {
	if strings.ContainsAny(s, " \t\"{}") {
		return `"` + strings.ReplaceAll(s, `"`, `\"`) + `"`
	}
	return s
}

var originHost = regexp.MustCompile(`^[A-Za-z0-9]([A-Za-z0-9.-]*[A-Za-z0-9])?(:[0-9]{1,5})?$`)

// MediaOrigin checks an address to fetch missing uploads from and returns
// its origin (scheme and host). A bare host gets https.
func MediaOrigin(raw string) (string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", fmt.Errorf("type the live site's address")
	}
	if !strings.Contains(raw, "://") {
		raw = "https://" + raw
	}
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.User != nil || !originHost.MatchString(u.Host) {
		return "", fmt.Errorf("%q isn't a web address like https://www.example.com", raw)
	}
	return u.Scheme + "://" + strings.ToLower(u.Host), nil
}
