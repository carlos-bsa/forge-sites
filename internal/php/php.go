// Package php runs the PHP versions installed from the ondrej/php PPA.
//
// apt installs /usr/sbin/php-fpmX.Y and /usr/bin/phpX.Y. ForgeSites does not use
// Ubuntu's phpX.Y-fpm services: its daemon starts php-fpm itself, as the
// user, with a config generated under the data directory. The system php.ini
// and conf.d (extensions) still load; ForgeSites' own overrides are added
// through PHP_INI_SCAN_DIR, so nothing under /etc/php is changed.
package php

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"forgesites/internal/paths"
	"forgesites/internal/supervisor"
)

// SbinDir is where apt puts php-fpm binaries. Tests move it.
var SbinDir = "/usr/sbin"

// BinDir is where apt puts the php CLI binaries. Tests move it.
var BinDir = "/usr/bin"

var fpmName = regexp.MustCompile(`^php-fpm(\d+\.\d+)$`)

// Installed lists the PHP versions with an FPM binary, newest first.
func Installed() []string {
	entries, err := os.ReadDir(SbinDir)
	if err != nil {
		return nil
	}
	var out []string
	for _, e := range entries {
		if m := fpmName.FindStringSubmatch(e.Name()); m != nil {
			out = append(out, m[1])
		}
	}
	sort.Slice(out, func(i, j int) bool { return Less(out[j], out[i]) })
	return out
}

// SystemDefault is the version Ubuntu's own `php` command runs (its
// update-alternatives choice), "" when there is none.
func SystemDefault() string {
	target, err := filepath.EvalSymlinks(filepath.Join(BinDir, "php"))
	if err != nil {
		return ""
	}
	v := strings.TrimPrefix(filepath.Base(target), "php")
	if !ValidVersion(v) {
		return ""
	}
	return v
}

// Less compares "8.2" < "8.10" numerically.
func Less(a, b string) bool {
	pa, pb := strings.Split(a, "."), strings.Split(b, ".")
	for i := 0; i < len(pa) && i < len(pb); i++ {
		x, _ := strconv.Atoi(pa[i])
		y, _ := strconv.Atoi(pb[i])
		if x != y {
			return x < y
		}
	}
	return len(pa) < len(pb)
}

// ValidVersion reports whether v looks like "8.3".
func ValidVersion(v string) bool { return regexp.MustCompile(`^\d+\.\d+$`).MatchString(v) }

// FPM is the php-fpm binary of a version.
func FPM(version string) string { return filepath.Join(SbinDir, "php-fpm"+version) }

// CLI is the php binary of a version.
func CLI(version string) string { return filepath.Join(BinDir, "php"+version) }

// Socket is the FPM socket Caddy sends a version's requests to.
func Socket(root, version string) string {
	return filepath.Join(paths.Run(root), "php"+strings.ReplaceAll(version, ".", "")+".sock")
}

// Packages lists the apt packages for a version with the WordPress extensions.
func Packages(version string) []string {
	exts := []string{"fpm", "cli", "mysql", "curl", "gd", "imagick", "intl", "mbstring",
		"xml", "zip", "bcmath", "soap", "opcache", "redis"}
	out := make([]string, len(exts))
	for i, e := range exts {
		out[i] = "php" + version + "-" + e
	}
	return out
}

// Options set when generating config.
type Options struct {
	Sendmail string // sendmail_path for Mailpit, "" to leave PHP's default
}

// devIni holds ForgeSites' development defaults, loaded after the system files.
func devIni(opts Options) string {
	var b strings.Builder
	b.WriteString("; Managed by ForgeSites. Overrides for local development; the system php.ini still loads first.\n")
	b.WriteString("memory_limit = 512M\nupload_max_filesize = 128M\npost_max_size = 128M\n")
	b.WriteString("max_execution_time = 300\ndisplay_errors = On\nerror_reporting = E_ALL\n")
	if opts.Sendmail != "" {
		fmt.Fprintf(&b, "sendmail_path = %q\n", opts.Sendmail)
	}
	return b.String()
}

// fpmConf is the whole php-fpm config: no includes from /etc, one pool.
func fpmConf(root, version string) string {
	run, logs := paths.Run(root), paths.Logs(root)
	return fmt.Sprintf(`; Managed by ForgeSites. Regenerated on every start.
[global]
pid = %s
error_log = %s
daemonize = no

[forgesites]
listen = %s
listen.mode = 0600
pm = ondemand
pm.max_children = 10
pm.process_idle_timeout = 60s
catch_workers_output = yes
clear_env = no
%s`, filepath.Join(run, "php"+version+"-fpm.pid"),
		filepath.Join(logs, "php"+version+"-fpm.log"),
		Socket(root, version), rootUser())
}

// rootUser names the pool's user when the daemon runs as root (containers,
// CI). As a normal user php-fpm runs the pool as that user and needs no line.
func rootUser() string {
	if os.Geteuid() != 0 {
		return ""
	}
	return "user = nobody\ngroup = nogroup\nlisten.owner = root\n"
}

func fpmArgs(conf string) []string {
	args := []string{"--nodaemonize", "--fpm-config", conf}
	if os.Geteuid() == 0 {
		args = append(args, "--allow-to-run-as-root")
	}
	return args
}

// Prepare writes a version's config files and returns the supervisor spec
// that runs it.
func Prepare(root, version string, opts Options) (supervisor.Spec, error) {
	if !ValidVersion(version) {
		return supervisor.Spec{}, fmt.Errorf("invalid PHP version %q", version)
	}
	if _, err := os.Stat(FPM(version)); err != nil {
		return supervisor.Spec{}, fmt.Errorf("PHP %s is not installed (no %s); run `forgesites php install %s`",
			version, FPM(version), version)
	}
	dir := paths.PHP(root, version)
	confd := filepath.Join(dir, "conf.d")
	for _, d := range []string{confd, paths.Run(root), paths.Logs(root)} {
		if err := os.MkdirAll(d, 0o700); err != nil {
			return supervisor.Spec{}, err
		}
	}
	conf := filepath.Join(dir, "php-fpm.conf")
	if err := os.WriteFile(conf, []byte(fpmConf(root, version)), 0o600); err != nil {
		return supervisor.Spec{}, err
	}
	if err := os.WriteFile(filepath.Join(confd, "99-forgesites.ini"), []byte(devIni(opts)), 0o600); err != nil {
		return supervisor.Spec{}, err
	}
	return supervisor.Spec{
		Name: "php" + version,
		Path: FPM(version),
		Args: fpmArgs(conf),
		// A leading ":" appends our folder to PHP's compiled-in scan dir, so
		// /etc/php/X.Y/fpm/conf.d (the extensions) still loads.
		Env:     []string{"PHP_INI_SCAN_DIR=:" + confd},
		LogFile: filepath.Join(paths.Logs(root), "php"+version+"-fpm.out"),
	}, nil
}
