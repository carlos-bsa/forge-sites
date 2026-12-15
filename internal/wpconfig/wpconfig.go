// Package wpconfig writes a WordPress site's local config file, the one
// Pantheon's wp-config.php loads when it isn't running on Pantheon
// (wp-config-local.php). ForgeSites never edits wp-config.php itself: it reads
// it to learn the local file's name, writes that file with the database,
// URLs, keys and mail settings, and keeps it out of git through the
// repository's own .git/info/exclude, which is never committed.
package wpconfig

import (
	"bytes"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
)

// Values go into the managed block.
type Values struct {
	DBName, DBUser, DBPassword, DBHost string
	URL                                string // https://acme.test
	SMTPPort                           int    // Mailpit, 0 = leave mail alone
	Secret                             []byte // per-install secret the keys derive from
	Debug                              bool   // WordPress debug mode, logged and not shown
	DebugLog                           string // where WP_DEBUG_LOG writes
	// Multisite: no WP_HOME/WP_SITEURL (they would send every subsite to the
	// main one); DOMAIN_CURRENT_SITE is set instead.
	Multisite bool
	// Redis, while it runs (0 / "" otherwise). Elasticsearch's constants
	// are in the site's env file: Pantheon defines them before wp-config.php.
	RedisPort   int
	RedisDB     int
	RedisPrefix string
}

// State says what ForgeSites did with a site's local file.
type State string

const (
	Written  State = "written"  // ForgeSites' file is in place
	Theirs   State = "theirs"   // a local file exists that ForgeSites didn't write
	NoLocal  State = "no-local" // wp-config.php loads no local file
	NoConfig State = "none"     // no wp-config.php
)

// Result is what Ensure found and did.
type Result struct {
	State State
	File  string // full path of the local file ("" with NoLocal or NoConfig)
	Note  string // one line for the app
}

const (
	begin = "// BEGIN ForgeSites"
	end   = "// END ForgeSites"
	// Files written before the rename (0.21.0 and older) carry these; the
	// next write replaces them.
	oldBegin = "// BEGIN SiteMan"
	oldEnd   = "// END SiteMan"
)

// ours reports whether ForgeSites (or SiteMan, before the rename) wrote b.
func ours(b []byte) bool {
	return bytes.Contains(b, []byte(begin)) || bytes.Contains(b, []byte(oldBegin))
}

// Find returns the folder holding wp-config.php: the docroot, or the folder
// above it (WordPress looks there too).
func Find(path, docroot string) (string, bool) {
	dirs := []string{filepath.Join(path, docroot)}
	if docroot != "" {
		dirs = append(dirs, path)
	}
	for _, d := range dirs {
		if _, err := os.Stat(filepath.Join(d, "wp-config.php")); err == nil {
			return d, true
		}
	}
	return "", false
}

// localRe finds a quoted PHP file name containing "local", as in
// file_exists(__DIR__ . '/wp-config-local.php').
var localRe = regexp.MustCompile(`['"]/?([A-Za-z0-9_.-]*local[A-Za-z0-9_.-]*\.php)['"]`)

// LocalName reads wp-config.php and returns the local file it loads.
func LocalName(wpConfig []byte) (string, bool) {
	for _, line := range strings.Split(string(wpConfig), "\n") {
		t := strings.TrimSpace(line)
		if strings.HasPrefix(t, "//") || strings.HasPrefix(t, "#") || strings.HasPrefix(t, "*") {
			continue
		}
		if m := localRe.FindStringSubmatch(t); m != nil && !strings.Contains(m[1], "sample") {
			return m[1], true
		}
	}
	return "", false
}

// Ensure writes the local file for a site whose wp-config.php is in dir.
// With replace, a local file ForgeSites didn't write is kept as
// <name>.before-forgesites and replaced.
func Ensure(dir string, v Values, replace bool) (Result, error) {
	main, err := os.ReadFile(filepath.Join(dir, "wp-config.php"))
	if err != nil {
		return Result{State: NoConfig, Note: "no wp-config.php yet"}, nil
	}
	name, ok := LocalName(main)
	if !ok {
		return Result{State: NoLocal, Note: "wp-config.php doesn't load a local file, so ForgeSites leaves it alone; set the database there"}, nil
	}
	file := filepath.Join(dir, name)
	old, err := os.ReadFile(file)
	switch {
	case errors.Is(err, os.ErrNotExist):
		old = nil
	case err != nil:
		return Result{}, err
	case !ours(old):
		if !replace {
			return Result{State: Theirs, File: file, Note: name + " exists and wasn't written by ForgeSites"}, nil
		}
		if err := os.WriteFile(file+".before-forgesites", old, 0o644); err != nil {
			return Result{}, err
		}
		_ = Exclude(dir, name+".before-forgesites")
		old = nil
	}
	next := Render(old, v)
	if !bytes.Equal(next, old) {
		if err := os.WriteFile(file, next, 0o644); err != nil {
			return Result{}, err
		}
	}
	if old == nil {
		if err := Exclude(dir, name); err != nil {
			return Result{State: Written, File: file, Note: "written, but not kept out of git: " + err.Error()}, nil
		}
	}
	return Result{State: Written, File: file, Note: name + " written by ForgeSites (not committed)"}, nil
}

// Render returns the file with the managed block replaced, keeping anything
// the user added below it.
func Render(old []byte, v Values) []byte {
	block := managed(v)
	if old == nil {
		return []byte("<?php\n" + block + "\n// Your own local settings can go below; ForgeSites keeps them.\n")
	}
	s := string(old)
	b, e := begin, end
	if !strings.Contains(s, begin) {
		b, e = oldBegin, oldEnd
	}
	i, j := strings.Index(s, b), strings.Index(s, e)
	if i < 0 || j < i {
		return old
	}
	rest := s[j+len(e):]
	rest = strings.TrimPrefix(rest, "\n")
	return []byte(s[:i] + block + rest)
}

func managed(v Values) string {
	var b strings.Builder
	b.WriteString(begin + ": rewritten when the site's database or address changes. Edit below the END line.\n")
	def := func(name string, value any) {
		var lit string
		switch x := value.(type) {
		case string:
			lit = "'" + strings.NewReplacer(`\`, `\\`, `'`, `\'`).Replace(x) + "'"
		case bool:
			lit = fmt.Sprint(x)
		case int:
			lit = fmt.Sprint(x)
		}
		fmt.Fprintf(&b, "defined('%s') || define('%s', %s);\n", name, name, lit)
	}
	b.WriteString("\n// Database (MariaDB in WSL)\n")
	def("DB_NAME", v.DBName)
	def("DB_USER", v.DBUser)
	def("DB_PASSWORD", v.DBPassword)
	def("DB_HOST", v.DBHost)
	def("DB_CHARSET", "utf8mb4")
	def("DB_COLLATE", "")
	b.WriteString("\n// Address\n")
	if v.Multisite {
		b.WriteString("// Multisite network: each subsite keeps its own address (in the database).\n")
		def("DOMAIN_CURRENT_SITE", hostOf(v.URL))
	} else {
		def("WP_HOME", v.URL)
		def("WP_SITEURL", v.URL)
	}
	def("WP_ENVIRONMENT_TYPE", "local")
	b.WriteString("\n// Keys, fixed for this site on this computer\n")
	for _, k := range []string{"AUTH_KEY", "SECURE_AUTH_KEY", "LOGGED_IN_KEY", "NONCE_KEY",
		"AUTH_SALT", "SECURE_AUTH_SALT", "LOGGED_IN_SALT", "NONCE_SALT"} {
		m := hmac.New(sha256.New, v.Secret)
		m.Write([]byte(v.DBName + "/" + k))
		def(k, base64.RawStdEncoding.EncodeToString(m.Sum(nil)))
	}
	if v.SMTPPort > 0 {
		b.WriteString("\n// Mail goes to Mailpit (mailpit.test), never out. PHP's mail() is sent\n// there by ForgeSites; these WP Mail SMTP constants send the plugin there too,\n// whatever its settings in the database say (Other SMTP mailer, no login).\n")
		def("WPMS_ON", true)
		def("WPMS_MAILER", "smtp")
		def("WPMS_SMTP_HOST", "127.0.0.1")
		def("WPMS_SMTP_PORT", v.SMTPPort)
		def("WPMS_SSL", "")
		def("WPMS_SMTP_AUTH", false)
		def("WPMS_SMTP_USER", "")
		def("WPMS_SMTP_PASS", "")
		def("WPMS_SMTP_AUTOTLS", false)
		def("WPMS_LOGS_ENABLED", true) // Pro's email log, handy while testing
		def("WPMS_LOGS_LOG_EMAIL_CONTENT", true)
	}
	if v.RedisPort > 0 {
		b.WriteString("\n// Redis (switched on in ForgeSites): this site's own database number and key\n// prefix, for Redis Object Cache and Pantheon's WP Redis.\n")
		def("WP_REDIS_HOST", "127.0.0.1")
		def("WP_REDIS_PORT", v.RedisPort)
		def("WP_REDIS_DATABASE", v.RedisDB)
		def("WP_REDIS_PREFIX", v.RedisPrefix)
		def("WP_CACHE_KEY_SALT", v.RedisPrefix)
	}
	if v.Debug {
		b.WriteString("\n// Debug mode (switched on in ForgeSites): notices and warnings go to the site's log,\n// which ForgeSites shows; nothing is printed on the page.\n")
		def("WP_DEBUG", true)
		if v.DebugLog != "" {
			def("WP_DEBUG_LOG", v.DebugLog)
		} else {
			def("WP_DEBUG_LOG", true)
		}
		def("WP_DEBUG_DISPLAY", false)
	}
	b.WriteString(end + "\n")
	return b.String()
}

// Exclude keeps name (in dir) out of git without changing anything that is
// committed: it does nothing when git already ignores the file, otherwise it
// adds the file to the repository's .git/info/exclude.
func Exclude(dir, name string) error {
	if _, err := exec.LookPath("git"); err != nil {
		return nil
	}
	top, err := exec.Command("git", "-C", dir, "rev-parse", "--show-toplevel").Output()
	if err != nil {
		return nil // not a git repository
	}
	if exec.Command("git", "-C", dir, "check-ignore", "-q", name).Run() == nil {
		return nil // already ignored
	}
	ex, err := exec.Command("git", "-C", dir, "rev-parse", "--git-path", "info/exclude").Output()
	if err != nil {
		return err
	}
	exclude := strings.TrimSpace(string(ex))
	if !filepath.IsAbs(exclude) {
		exclude = filepath.Join(dir, exclude)
	}
	rel, err := filepath.Rel(strings.TrimSpace(string(top)), filepath.Join(dir, name))
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(exclude), 0o755); err != nil {
		return err
	}
	f, err := os.OpenFile(exclude, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	defer f.Close()
	_, err = fmt.Fprintf(f, "\n# Local config written by ForgeSites\n/%s\n", filepath.ToSlash(rel))
	return err
}

// hostOf is the host of a URL, without scheme or port.
func hostOf(u string) string {
	u = strings.TrimPrefix(strings.TrimPrefix(u, "https://"), "http://")
	u, _, _ = strings.Cut(u, "/")
	host, _, _ := strings.Cut(u, ":")
	return host
}
