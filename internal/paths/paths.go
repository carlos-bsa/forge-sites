// Package paths names the folders ForgeSites keeps its state in.
//
// Everything lives under one data directory, by default ~/.local/share/siteman
// (or $XDG_DATA_HOME/siteman). Tests and power users can move it with
// $SITEMAN_HOME.
package paths

import (
	"os"
	"path/filepath"
)

// Root returns the data directory.
func Root() string {
	if dir := os.Getenv("SITEMAN_HOME"); dir != "" {
		return dir
	}
	if dir := os.Getenv("XDG_DATA_HOME"); dir != "" {
		return filepath.Join(dir, "siteman")
	}
	home, err := os.UserHomeDir()
	if err != nil {
		home = "."
	}
	return filepath.Join(home, ".local", "share", "siteman")
}

// Config is the daemon-owned config.json.
func Config(root string) string { return filepath.Join(root, "config.json") }

// Token is the API token clients send.
func Token(root string) string { return filepath.Join(root, "api-token") }

// Run holds sockets and pid files.
func Run(root string) string { return filepath.Join(root, "run") }

// Logs holds one log file per supervised process.
func Logs(root string) string { return filepath.Join(root, "logs") }

// PHP holds the generated FPM and ini config per PHP version (the binaries come from apt).
func PHP(root, version string) string { return filepath.Join(root, "php", version) }

// MariaDB holds an unpacked MariaDB release.
func MariaDB(root, version string) string { return filepath.Join(root, "mariadb", version) }

// MariaDBData holds the data directory of a MariaDB version.
func MariaDBData(root, version string) string {
	return filepath.Join(root, "data", "mariadb", version)
}

// Caddy holds Caddy's storage: the local CA and issued certificates.
func Caddy(root string) string { return filepath.Join(root, "caddy") }

// Ensure creates dir (and parents) with private permissions and returns it.
func Ensure(dir string) (string, error) {
	return dir, os.MkdirAll(dir, 0o700)
}

// SiteErrorLog is a site's own PHP (and WordPress debug) error log.
func SiteErrorLog(root, site string) string { return filepath.Join(Logs(root), "php-"+site+".log") }

// SiteAccessLog is a site's request log, written by Caddy.
func SiteAccessLog(root, site string) string { return filepath.Join(Logs(root), "site-"+site+".log") }

// Snapshots is where a site's database snapshots are kept.
func Snapshots(root, site string) string { return filepath.Join(root, "snapshots", site) }

// SiteEnv is the PHP file that sets a site's environment variables (SITEMAN_*
// and, if switched on, Pantheon's). PHP loads it before every request and
// every `php`/`wp` command in the site's folder (auto_prepend_file).
func SiteEnv(root, site string) string { return filepath.Join(root, "env", site+".php") }

// Jobs holds the background jobs (Pantheon pulls and pushes): a .json and
// a .log per job.
func Jobs(root string) string { return filepath.Join(root, "jobs") }
