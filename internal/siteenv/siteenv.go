// Package siteenv writes the environment variables ForgeSites gives each site.
//
// Every PHP site gets FORGESITES=1 and ForgeSites' database, address and mail
// settings as FORGESITES_* variables, so a site's own wp-config-local.php can
// use them (if (getenv('FORGESITES')) { ... }). A Pantheon site can also get
// Pantheon's variables (PANTHEON_ENVIRONMENT=lando, DB_NAME, keys...), as
// Lando sets them, so the committed Pantheon wp-config.php works unchanged.
//
// The values go into a small PHP file that PHP loads first
// (auto_prepend_file), for web requests and terminal commands alike. It sets
// $_ENV, $_SERVER and getenv(): Pantheon's wp-config reads $_ENV, which
// PHP-FPM wouldn't fill from FastCGI variables.
package siteenv

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// Values are what one site's environment is made from.
type Values struct {
	Site       string // ForgeSites' name for it
	DBName     string // "" when the site has no database
	DBUser     string
	DBPassword string
	DBHost     string // "127.0.0.1:3306"
	URL        string
	SMTPPort   int
	Pantheon   bool   // also set Pantheon's variables
	PantheonID string // Pantheon site name, for PANTHEON_SITE_NAME
	Secret     []byte // per-install secret the WordPress keys derive from
	// Redis and Elasticsearch, while they run (0 / "" otherwise).
	RedisPort   int
	RedisDB     int
	RedisPrefix string
	SearchURL   string
	IndexPrefix string
}

// Vars returns the variables for a site.
func Vars(v Values) map[string]string {
	host, port, err := net.SplitHostPort(v.DBHost)
	if err != nil {
		host, port = v.DBHost, "3306"
	}
	m := map[string]string{
		"FORGESITES":      "1",
		"FORGESITES_SITE": v.Site,
		"FORGESITES_URL":  v.URL,
	}
	if v.SMTPPort > 0 {
		m["FORGESITES_SMTP_HOST"] = "127.0.0.1"
		m["FORGESITES_SMTP_PORT"] = fmt.Sprint(v.SMTPPort)
	}
	if v.RedisPort > 0 {
		m["FORGESITES_REDIS_HOST"] = "127.0.0.1"
		m["FORGESITES_REDIS_PORT"] = fmt.Sprint(v.RedisPort)
		m["FORGESITES_REDIS_DB"] = fmt.Sprint(v.RedisDB)
		m["FORGESITES_REDIS_PREFIX"] = v.RedisPrefix
	}
	if v.SearchURL != "" {
		m["FORGESITES_ELASTICSEARCH_URL"] = v.SearchURL
		m["FORGESITES_ELASTICSEARCH_PREFIX"] = v.IndexPrefix
	}
	if v.DBName != "" {
		m["FORGESITES_DB_NAME"] = v.DBName
		m["FORGESITES_DB_USER"] = v.DBUser
		m["FORGESITES_DB_PASSWORD"] = v.DBPassword
		m["FORGESITES_DB_HOST"] = host + ":" + port
	}
	// The same under their names from before the rename (SITEMAN_*), for
	// sites whose own config already reads those.
	for k, val := range m {
		if strings.HasPrefix(k, "FORGESITES") {
			m["SITEMAN"+strings.TrimPrefix(k, "FORGESITES")] = val
		}
	}
	if v.Pantheon {
		name := v.PantheonID
		if name == "" {
			name = v.Site
		}
		m["PANTHEON_ENVIRONMENT"] = "lando"
		m["PANTHEON_SITE_NAME"] = name
		m["FRAMEWORK"] = "wordpress"
		m["DB_HOST"] = host
		m["DB_PORT"] = port
		m["DB_NAME"] = v.DBName
		m["DB_USER"] = v.DBUser
		m["DB_PASSWORD"] = v.DBPassword
		if v.RedisPort > 0 {
			// Pantheon's object cache (wp-redis) reads these.
			m["CACHE_HOST"] = "127.0.0.1"
			m["CACHE_PORT"] = fmt.Sprint(v.RedisPort)
			m["CACHE_PASSWORD"] = ""
			m["CACHE_DB"] = fmt.Sprint(v.RedisDB)
		}
		for _, k := range []string{"AUTH_KEY", "SECURE_AUTH_KEY", "LOGGED_IN_KEY", "NONCE_KEY",
			"AUTH_SALT", "SECURE_AUTH_SALT", "LOGGED_IN_SALT", "NONCE_SALT"} {
			h := hmac.New(sha256.New, v.Secret)
			h.Write([]byte(v.DBName + "/" + k)) // the same keys ForgeSites' own local config uses
			m[k] = base64.RawStdEncoding.EncodeToString(h.Sum(nil))
		}
	}
	return m
}

// PHP renders the file that sets the variables.
func PHP(site string, vars map[string]string, consts ...map[string]string) string {
	keys := make([]string, 0, len(vars))
	for k := range vars {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	var b strings.Builder
	fmt.Fprintf(&b, "<?php\n// Written by ForgeSites for %s, loaded before every request and `php`/`wp`\n// command (auto_prepend_file). Regenerated on every change; don't edit.\n", site)
	b.WriteString("foreach ([\n")
	for _, k := range keys {
		fmt.Fprintf(&b, "\t%s => %s,\n", phpString(k), phpString(vars[k]))
	}
	b.WriteString("] as $k => $v) {\n\t$_ENV[$k] = $v;\n\t$_SERVER[$k] = $v;\n\tputenv(\"$k=$v\");\n}\nunset($k, $v);\n")
	for _, c := range consts {
		names := make([]string, 0, len(c))
		for k := range c {
			names = append(names, k)
		}
		sort.Strings(names)
		for _, k := range names {
			fmt.Fprintf(&b, "defined(%s) || define(%s, %s);\n", phpString(k), phpString(k), phpString(c[k]))
		}
	}
	return b.String()
}

func phpString(s string) string {
	return "'" + strings.NewReplacer(`\`, `\\`, `'`, `\'`).Replace(s) + "'"
}

// Write writes a site's file when it changed. It holds a password: 0600 in
// a 0700 folder, as the PHP-FPM pools run as the same user. A daemon running
// as root (containers) runs its pools as nobody, which must read it too.
func Write(file, site string, vars map[string]string, consts ...map[string]string) error {
	text := PHP(site, vars, consts...)
	dirMode, mode := os.FileMode(0o700), os.FileMode(0o600)
	if os.Geteuid() == 0 {
		dirMode, mode = 0o755, 0o644
	}
	if err := os.MkdirAll(filepath.Dir(file), dirMode); err != nil {
		return err
	}
	_ = os.Chmod(filepath.Dir(file), dirMode)
	if old, err := os.ReadFile(file); err == nil && string(old) == text {
		_ = os.Chmod(file, mode)
		return nil
	}
	tmp := file + ".tmp"
	if err := os.WriteFile(tmp, []byte(text), mode); err != nil {
		return err
	}
	return os.Rename(tmp, file)
}

// Snippet is what a site's own wp-config-local.php needs to use ForgeSites'
// settings when it runs under ForgeSites, and its own elsewhere.
const Snippet = `if (getenv('FORGESITES')) {
    define('DB_NAME', getenv('FORGESITES_DB_NAME'));
    define('DB_USER', getenv('FORGESITES_DB_USER'));
    define('DB_PASSWORD', getenv('FORGESITES_DB_PASSWORD'));
    define('DB_HOST', getenv('FORGESITES_DB_HOST'));
    define('WP_HOME', getenv('FORGESITES_URL'));
    define('WP_SITEURL', getenv('FORGESITES_URL'));
}`

// UsesForgeSites reports whether a local config file already reads ForgeSites'
// variables.
func UsesForgeSites(file string) bool {
	data, err := os.ReadFile(file)
	return err == nil && (strings.Contains(string(data), "FORGESITES") || strings.Contains(string(data), "SITEMAN"))
}
