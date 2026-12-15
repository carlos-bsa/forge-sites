// Package shim makes `php` in a terminal follow the site you are in.
//
// Setup links /usr/local/bin/php to the forgesites binary. Run under the name
// "php", forgesites finds the project around the current folder, resolves its
// PHP version exactly as the daemon does for the web server (config.json
// pin, then pantheon.yml / .forgesites, then the default) and runs
// /usr/bin/phpX.Y. wp-cli and composer start with `#!/usr/bin/env php`, so
// they follow too. FORGESITES_PHP=8.2 overrides it for one command.
package shim

import (
	"os"
	"path/filepath"
	"strings"
	"syscall"

	"forgesites/internal/config"
	"forgesites/internal/paths"
	"forgesites/internal/php"
	"forgesites/internal/project"
	"forgesites/internal/versions"
)

// Link is where setup puts the php shim.
const Link = "/usr/local/bin/php"

// Fallback is the system's own php (Ubuntu's alternatives default).
var Fallback = "/usr/bin/php"

// markers are files that make a folder a project root on their own.
var markers = []string{"pantheon.yml", "pantheon.upstream.yml", ".forgesites", "wp-config.php"}

// Project finds the project folder around dir and its recorded site, if any.
func Project(cfg config.Config, dir string) (string, config.Site, bool) {
	dir = filepath.Clean(dir)
	within := func(root string) bool {
		root = filepath.Clean(root)
		return dir == root || strings.HasPrefix(dir, root+string(filepath.Separator))
	}
	// A site added by hand: the longest matching path wins.
	best, bestLen := config.Site{}, -1
	for _, s := range cfg.Sites {
		if within(s.Path) && len(s.Path) > bestLen {
			best, bestLen = s, len(s.Path)
		}
	}
	if bestLen >= 0 {
		return filepath.Clean(best.Path), best, true
	}
	// A folder inside a project folder.
	for _, f := range cfg.ScanFolders {
		f = filepath.Clean(f)
		if dir != f && within(f) {
			first := strings.SplitN(strings.TrimPrefix(dir, f+string(filepath.Separator)), string(filepath.Separator), 2)[0]
			return filepath.Join(f, first), config.Site{Name: config.Slug(first)}, true
		}
	}
	// Anywhere else: the nearest folder with a project file.
	for d := dir; ; d = filepath.Dir(d) {
		for _, m := range markers {
			if _, err := os.Stat(filepath.Join(d, m)); err == nil {
				return d, config.Site{Name: config.Slug(filepath.Base(d))}, true
			}
		}
		if filepath.Dir(d) == d {
			return "", config.Site{}, false
		}
	}
}

// Resolve returns the PHP version for dir, where it came from, and the
// binary to run.
func Resolve(root, dir string) (versions.Choice, string) {
	cfg := config.Default()
	if store, err := config.Open(paths.Config(root)); err == nil {
		cfg = store.Get()
	}
	choice := versions.Choice{Version: cfg.DefaultPHP, Source: "default"}
	if v := os.Getenv("FORGESITES_PHP"); php.ValidVersion(v) {
		choice = versions.Choice{Version: v, Source: "FORGESITES_PHP"}
	} else if pdir, site, ok := Project(cfg, dir); ok {
		choice = versions.PHP(cfg, site, project.Inspect(pdir))
	}
	for _, v := range []string{choice.Version, cfg.DefaultPHP} {
		if bin := php.CLI(v); exists(bin) {
			return choice, bin
		}
	}
	return choice, Fallback
}

func exists(p string) bool {
	st, err := os.Stat(p)
	return err == nil && !st.IsDir()
}

// Exec replaces this process with the right php. args excludes argv[0].
func Exec(root string, args []string) error {
	dir, _ := os.Getwd()
	_, bin := Resolve(root, dir)
	if self, err := filepath.EvalSymlinks(bin); err == nil && self == mustSelf() {
		return os.ErrInvalid // never call ourselves
	}
	argv := append([]string{bin}, EnvArgs(root, dir)...)
	return syscall.Exec(bin, append(argv, args...), os.Environ())
}

// EnvArgs are the php options that load the environment variables of the
// site around dir (FORGESITES_*, and Pantheon's when switched on), the same
// file the web server loads, so terminal commands see what requests see.
func EnvArgs(root, dir string) []string {
	cfg := config.Default()
	if store, err := config.Open(paths.Config(root)); err == nil {
		cfg = store.Get()
	}
	_, site, ok := Project(cfg, dir)
	if !ok || site.Name == "" {
		return nil
	}
	file := paths.SiteEnv(root, site.Name)
	if !exists(file) {
		return nil
	}
	return []string{"-d", "auto_prepend_file=" + file}
}

func mustSelf() string {
	self, _ := os.Executable()
	self, _ = filepath.EvalSymlinks(self)
	return self
}
