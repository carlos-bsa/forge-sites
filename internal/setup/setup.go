// Package setup does the one-time root steps: the systemd unit that runs the
// daemon with permission to bind ports 80/443, a polkit rule so the user can
// start and stop it without a password, the systemd-resolved drop-in for
// .test, and PHP installs from the ondrej PPA.
//
// Every root step goes through `sudo` and is printed before it runs.
package setup

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"os/user"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"forgesites/internal/config"
	"forgesites/internal/mariadb"
	"forgesites/internal/paths"
	"forgesites/internal/php"
	"forgesites/internal/shim"
)

// Files setup writes. Tests and dry runs read them from here.
const (
	UnitPath = "/etc/systemd/system/forgesites.service"
	// OldUnitPath is the per-user template (siteman@<user>) used before 0.7.1.
	OldUnitPath = "/etc/systemd/system/siteman@.service"
	// UnitName is ForgeSites' service: one per WSL distro, run as its user.
	UnitName     = "forgesites.service"
	PolkitPath   = "/etc/polkit-1/rules.d/50-forgesites.rules"
	ResolvedPath = "/etc/systemd/resolved.conf.d/forgesites.conf"
	WSLConf      = "/etc/wsl.conf"
	Bin          = "/usr/local/bin/forgesites"
)

// What setup installed while ForgeSites was called SiteMan (0.21.0 and
// older). Setup moves an install from then over (see fromSiteMan).
const (
	siteManUnit     = "siteman.service"
	siteManUnitPath = "/etc/systemd/system/siteman.service"
	siteManPolkit   = "/etc/polkit-1/rules.d/50-siteman.rules"
	siteManResolved = "/etc/systemd/resolved.conf.d/siteman.conf"
	// SiteManBin stays as a link to Bin, so what still calls it (a Claude
	// config, a script) keeps working.
	SiteManBin = "/usr/local/bin/siteman"
)

// DataDir is username's data folder as root sees it (paths.Root's default).
func DataDir(u *user.User) string { return filepath.Join(u.HomeDir, ".local", "share", "forgesites") }

// siteManDataDir is that folder's name before the rename.
func siteManDataDir(u *user.User) string { return filepath.Join(u.HomeDir, ".local", "share", "siteman") }

// fromSiteMan moves an install from before the rename over: it stops and
// removes siteman.service with its polkit rule and DNS drop-in, and moves
// ~/.local/share/siteman to ~/.local/share/forgesites, leaving a link at the
// old name (paths written into config files and scripts keep working). It
// runs before the new unit starts and does nothing on a new install or one
// already moved.
func fromSiteMan(u *user.User) error {
	if _, err := os.Stat(siteManUnitPath); err == nil {
		fmt.Println("Moving SiteMan's service over to ForgeSites")
		_ = sudo("systemctl", "disable", "--now", siteManUnit)
		for _, p := range []string{siteManUnitPath, siteManPolkit, siteManResolved} {
			_ = sudo("rm", "-f", p)
		}
		_ = sudo("systemctl", "daemon-reload")
	}
	return moveData(siteManDataDir(u), DataDir(u), u)
}

// moveData renames old to new when only old exists and links old to new.
func moveData(old, new string, u *user.User) error {
	fi, err := os.Lstat(old)
	if err != nil || fi.Mode()&os.ModeSymlink != 0 {
		return nil // nothing there, or already moved
	}
	if _, err := os.Lstat(new); err == nil {
		return nil // both exist: leave them for a person to look at
	}
	fmt.Printf("Moving %s to %s\n", old, new)
	if err := os.Rename(old, new); err != nil {
		return fmt.Errorf("move %s: %w", old, err)
	}
	if err := os.Symlink(filepath.Base(new), old); err != nil {
		return err
	}
	if u != nil && os.Geteuid() == 0 {
		uid, _ := strconv.Atoi(u.Uid)
		gid, _ := strconv.Atoi(u.Gid)
		_ = os.Lchown(old, uid, gid)
	}
	return nil
}

// Unit is the systemd unit, forgesites.service, running as username.
func Unit(binary, username string) string {
	return fmt.Sprintf(`# Managed by ForgeSites
[Unit]
Description=ForgeSites local sites for %s
After=network.target

[Service]
User=%s
ExecStart=%s daemon
AmbientCapabilities=CAP_NET_BIND_SERVICE
Restart=always
RestartSec=2

[Install]
WantedBy=multi-user.target
`, username, username, binary)
}

// Polkit lets ForgeSites' user start, stop and restart forgesites.service.
func Polkit(username string) string {
	return fmt.Sprintf(`// Managed by ForgeSites
polkit.addRule(function(action, subject) {
    if (action.id == "org.freedesktop.systemd1.manage-units" &&
        action.lookup("unit") == "forgesites.service" && subject.user == %q &&
        ["start", "stop", "restart"].indexOf(action.lookup("verb")) >= 0) {
        return polkit.Result.YES;
    }
});
`, username)
}

// dropOldUnit stops and removes the siteman@<user> template from before
// 0.7.1, so only forgesites.service is left.
func dropOldUnit(username string) {
	if _, err := os.Stat(OldUnitPath); err != nil {
		return
	}
	_ = sudo("systemctl", "disable", "--now", "siteman@"+username+".service")
	_ = sudo("rm", "-f", OldUnitPath)
}

// Resolved sends only .<tld> lookups to ForgeSites' DNS server.
func Resolved(tld string, port int) string {
	return fmt.Sprintf("# Managed by ForgeSites\n[Resolve]\nDNS=127.0.0.1:%d\nDomains=~%s\n", port, tld)
}

// IsWSL reports whether we run inside WSL.
func IsWSL() bool {
	if os.Getenv("WSL_DISTRO_NAME") != "" {
		return true
	}
	data, _ := os.ReadFile("/proc/version")
	return strings.Contains(strings.ToLower(string(data)), "microsoft")
}

// SystemdRunning reports whether systemd is PID 1.
func SystemdRunning() bool {
	_, err := os.Stat("/run/systemd/system")
	return err == nil
}

// Run performs setup for the current user, asking for sudo for root steps.
func Run(root string) error {
	u, err := user.Current()
	if err != nil {
		return err
	}
	if u.Uid == "0" {
		return errors.New("run `forgesites setup` as your own user, not root; it asks for sudo when needed (or `forgesites setup --for <user>` as root)")
	}
	return run(root, u)
}

// RunFor performs setup as root for another user. The Windows app uses it
// through `wsl.exe -u root`, so no sudo password is needed.
func RunFor(username string) error {
	if os.Geteuid() != 0 {
		return errors.New("--for needs root")
	}
	u, err := user.Lookup(username)
	if err != nil {
		return err
	}
	if u.Uid == "0" {
		return errors.New("ForgeSites runs as a normal user, not root")
	}
	return run(DataDir(u), u)
}

func run(root string, u *user.User) error {
	if !SystemdRunning() {
		if IsWSL() {
			return errors.New("systemd isn't running in this WSL distro. Add\n\n  [boot]\n  systemd=true\n\nto /etc/wsl.conf, run `wsl --shutdown` in Windows, reopen WSL and run `forgesites setup` again")
		}
		return errors.New("ForgeSites needs systemd")
	}
	bin, err := os.Executable()
	if err != nil {
		return err
	}
	bin, _ = filepath.EvalSymlinks(bin)
	if strings.HasPrefix(bin, "/tmp/") {
		return fmt.Errorf("install forgesites somewhere permanent first (for example ~/.local/bin), not %s", bin)
	}
	if err := fromSiteMan(u); err != nil {
		return err
	}

	store, err := config.Open(paths.Config(root))
	if err != nil {
		return err
	}
	cfg := store.Get()
	if os.Geteuid() != 0 { // as root, leave the user's files to the daemon
		if err := store.Update(func(*config.Config) error { return nil }); err != nil { // write defaults
			return err
		}
	}

	fmt.Println("ForgeSites setup. These steps need root:")
	steps := []struct {
		path, body string
	}{
		{UnitPath, Unit(bin, u.Username)},
		{PolkitPath, Polkit(u.Username)},
	}
	if !IsWSL() {
		// In WSL /etc/resolv.conf is generated by WSL, so the drop-in would do
		// nothing; Windows-side DNS is handled by the Windows helper instead.
		steps = append(steps, struct{ path, body string }{ResolvedPath, Resolved(cfg.TLD, cfg.Ports.DNS)})
	}
	dropOldUnit(u.Username)
	for _, s := range steps {
		if err := sudoWrite(s.path, s.body); err != nil {
			return err
		}
	}
	// `php` in a terminal follows the site you are in (see package shim).
	if err := sudo("ln", "-sfn", bin, shim.Link); err != nil {
		return err
	}
	if bin == Bin {
		if err := sudo("ln", "-sfn", Bin, SiteManBin); err != nil {
			return err
		}
	}
	unit := UnitName
	cmds := [][]string{{"systemctl", "daemon-reload"}, {"systemctl", "enable", unit}, {"systemctl", "restart", unit}}
	if !IsWSL() {
		cmds = append(cmds, []string{"systemctl", "restart", "systemd-resolved"})
	}
	for _, c := range cmds {
		if err := sudo(c...); err != nil {
			return err
		}
	}
	// One MariaDB for every site: when Ubuntu has one, give ForgeSites a user in it.
	if os.Geteuid() == 0 {
		if v, err := GrantMariaDB(u.Username); err != nil {
			fmt.Println("MariaDB:", err)
		} else if v != "" {
			fmt.Printf("MariaDB %s (system): ForgeSites' user is ready\n", v)
		}
	} else if _, err := mariadb.FindSystem(); err == nil {
		if err := sudo(bin, "db", "grant", "--for", u.Username); err != nil {
			fmt.Println("MariaDB:", err)
		}
	}
	fmt.Printf("\nDone. ForgeSites runs as %s. Next: `forgesites doctor`, then `forgesites sites`.\n", unit)
	if len(php.Installed()) == 0 {
		fmt.Printf("No PHP found yet: `forgesites php install %s`.\n", cfg.DefaultPHP)
	}
	return nil
}

// GrantMariaDB runs as root: it starts the system MariaDB if it is stopped
// and creates ForgeSites' user in it, with the password kept in username's
// ForgeSites folder. It returns the system version, "" when there is none.
func GrantMariaDB(username string) (string, error) {
	if os.Geteuid() != 0 {
		return "", errors.New("needs root")
	}
	u, err := user.Lookup(username)
	if err != nil {
		return "", err
	}
	root := DataDir(u)
	if err := moveData(siteManDataDir(u), root, u); err != nil {
		return "", err
	}
	// Create the folder as the user, so no parent ends up owned by root.
	if err := exec.Command("runuser", "-u", username, "--", "mkdir", "-p", root).Run(); err != nil {
		return "", fmt.Errorf("create %s: %w", root, err)
	}
	uid, _ := strconv.Atoi(u.Uid)
	gid, _ := strconv.Atoi(u.Gid)
	return mariadb.GrantSystem(root, uid, gid)
}

// InstallPHP adds the ondrej PPA when needed, installs a version with the
// WordPress extensions, and disables Ubuntu's own FPM service for it so only
// ForgeSites runs it.
func InstallPHP(version string) error {
	if !ppaPresent() {
		if err := sudo("add-apt-repository", "-y", "ppa:ondrej/php"); err != nil {
			return err
		}
	}
	if err := AptInstall(php.Packages(version)); err != nil {
		return err
	}
	_ = sudo("systemctl", "disable", "--now", "php"+version+"-fpm")
	fmt.Printf("PHP %s installed. ForgeSites picks it up within a few seconds.\n", version)
	return nil
}

// AptInstall installs packages without extras ForgeSites doesn't need.
// apt-get update fetches every package list; it is skipped when the PPA's
// list is fresh, and run anyway if the install can't find a package.
func AptInstall(pkgs []string) error {
	install := append([]string{"apt-get", "install", "-y", "--no-install-recommends",
		"-o", "Dpkg::Options::=--force-confold"}, pkgs...)
	if !ppaListFresh(24 * time.Hour) {
		if err := sudo("apt-get", "update"); err != nil {
			return err
		}
	} else {
		fmt.Println("  (package lists are less than a day old; skipping apt-get update)")
	}
	if err := sudo(install...); err != nil {
		fmt.Println("  retrying after apt-get update")
		if err := sudo("apt-get", "update"); err != nil {
			return err
		}
		return sudo(install...)
	}
	return nil
}

// InstallExtensions installs PHP extensions for one version ("redis",
// "xdebug" ...) from the ondrej PPA.
func InstallExtensions(version string, names []string) error {
	if !php.ValidVersion(version) {
		return fmt.Errorf("invalid PHP version %q", version)
	}
	var pkgs []string
	for _, n := range names {
		if !php.ValidExt(n) {
			return fmt.Errorf("invalid extension name %q", n)
		}
		pkgs = append(pkgs, "php"+version+"-"+n)
	}
	if len(pkgs) == 0 {
		return errors.New("name at least one extension")
	}
	if err := AptInstall(pkgs); err != nil {
		return err
	}
	_ = sudo("systemctl", "disable", "--now", "php"+version+"-fpm") // a new package may re-enable it
	fmt.Printf("Installed for PHP %s: %s\n", version, strings.Join(names, ", "))
	return nil
}

// ppaListFresh reports whether apt's list for the ondrej PPA is newer than age.
func ppaListFresh(age time.Duration) bool {
	matches, _ := filepath.Glob("/var/lib/apt/lists/*ondrej*php*Packages*")
	for _, m := range matches {
		if st, err := os.Stat(m); err == nil && time.Since(st.ModTime()) < age {
			return true
		}
	}
	return false
}

func ppaPresent() bool {
	matches, _ := filepath.Glob("/etc/apt/sources.list.d/ondrej-*php*")
	return len(matches) > 0
}

// Systemctl starts, stops or restarts the user's unit.
func Systemctl(verb string) error {
	cmd := exec.Command("systemctl", verb, UnitName)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
	return cmd.Run()
}

func sudoWrite(path, body string) error {
	tmp, err := os.CreateTemp("", "forgesites-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	if _, err := tmp.WriteString(body); err != nil {
		return err
	}
	tmp.Close()
	if err := sudo("mkdir", "-p", filepath.Dir(path)); err != nil {
		return err
	}
	return sudo("install", "-m", "0644", tmp.Name(), path)
}

// sudo runs a root step: directly when already root, otherwise through sudo.
func sudo(args ...string) error {
	if os.Geteuid() == 0 {
		fmt.Println("  #", strings.Join(args, " "))
		cmd := exec.Command(args[0], args[1:]...)
		cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
		cmd.Env = append(os.Environ(), "DEBIAN_FRONTEND=noninteractive")
		if err := cmd.Run(); err != nil {
			return fmt.Errorf("%s: %w", strings.Join(args, " "), err)
		}
		return nil
	}
	fmt.Println("  $ sudo", strings.Join(args, " "))
	cmd := exec.Command("sudo", args...)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("sudo %s: %w", strings.Join(args, " "), err)
	}
	return nil
}

// EnableSystemd turns systemd on in /etc/wsl.conf (as root), keeping the
// rest of the file. WSL must then be restarted (`wsl --shutdown`).
func EnableSystemd() error {
	if os.Geteuid() != 0 {
		return errors.New("--enable-systemd needs root")
	}
	data, err := os.ReadFile(WSLConf)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	updated := withSystemd(string(data))
	if updated == string(data) {
		return nil
	}
	return os.WriteFile(WSLConf, []byte(updated), 0o644)
}

// withSystemd sets systemd=true in the [boot] section of a wsl.conf.
func withSystemd(conf string) string {
	lines := strings.Split(strings.TrimRight(conf, "\n"), "\n")
	if conf == "" {
		lines = nil
	}
	section, boot := "", -1
	for i, l := range lines {
		t := strings.TrimSpace(l)
		if strings.HasPrefix(t, "[") && strings.HasSuffix(t, "]") {
			section = strings.ToLower(t)
			if section == "[boot]" {
				boot = i
			}
			continue
		}
		if section == "[boot]" {
			k, _, ok := strings.Cut(t, "=")
			if ok && strings.TrimSpace(strings.ToLower(k)) == "systemd" {
				lines[i] = "systemd=true"
				return strings.Join(lines, "\n") + "\n"
			}
		}
	}
	if boot >= 0 {
		lines = append(lines[:boot+1], append([]string{"systemd=true"}, lines[boot+1:]...)...)
	} else {
		if len(lines) > 0 {
			lines = append(lines, "")
		}
		lines = append(lines, "[boot]", "systemd=true")
	}
	return strings.Join(lines, "\n") + "\n"
}

// Uninstall removes what setup added, as root, for username: the service,
// the polkit rule, the DNS drop-in and /usr/local/bin/forgesites. Sites, their
// databases and ForgeSites' data folder stay unless deleteData is set. PHP and
// apt packages are left installed.
func Uninstall(username string, deleteData bool) error {
	if os.Geteuid() != 0 {
		return errors.New("uninstall needs root (the app runs it with `wsl -u root`; by hand: sudo forgesites uninstall --for $USER)")
	}
	u, err := user.Lookup(username)
	if err != nil {
		return err
	}
	dropOldUnit(u.Username)
	_ = sudo("systemctl", "disable", "--now", UnitName)
	if _, err := os.Stat(siteManUnitPath); err == nil {
		_ = sudo("systemctl", "disable", "--now", siteManUnit)
	}
	for _, p := range []string{UnitPath, PolkitPath, ResolvedPath, siteManUnitPath, siteManPolkit, siteManResolved} {
		if err := os.Remove(p); err == nil {
			fmt.Println("  removed", p)
		}
	}
	_ = sudo("systemctl", "daemon-reload")
	if !IsWSL() {
		_ = sudo("systemctl", "restart", "systemd-resolved")
	}
	if deleteData {
		data := DataDir(u)
		if err := os.RemoveAll(data); err != nil {
			return err
		}
		_ = os.RemoveAll(siteManDataDir(u)) // the link left by the move, or the old folder
		fmt.Println("  removed", data, "(ForgeSites' settings and every database it ran)")
	}
	if target, err := os.Readlink(shim.Link); err == nil && (filepath.Base(target) == "forgesites" || filepath.Base(target) == "siteman") {
		_ = os.Remove(shim.Link)
		fmt.Println("  removed", shim.Link)
	}
	for _, p := range []string{Bin, SiteManBin} {
		if err := os.Remove(p); err == nil {
			fmt.Println("  removed", p)
		}
	}
	fmt.Println("ForgeSites is uninstalled from WSL. Your site folders were not touched.")
	return nil
}

// InstallRedis installs Ubuntu's Redis (when missing), the phpredis
// extension for every PHP version installed (Pantheon's WP Redis needs it;
// Redis Object Cache uses it when there), and switches off Ubuntu's own
// redis-server service, so ForgeSites' daemon can run Redis on the port while
// it is switched on.
func InstallRedis() error {
	var pkgs []string
	if _, err := exec.LookPath("redis-server"); err != nil {
		if _, err := os.Stat("/usr/bin/redis-server"); err != nil {
			pkgs = append(pkgs, "redis-server", "redis-tools")
		}
	}
	for _, v := range php.Installed() {
		pkg := "php" + v + "-redis"
		out, _ := exec.Command("dpkg-query", "-W", "-f", "${db:Status-Status}", pkg).Output()
		if strings.TrimSpace(string(out)) != "installed" {
			pkgs = append(pkgs, pkg)
		}
	}
	if len(pkgs) > 0 {
		if err := AptInstall(pkgs); err != nil {
			return err
		}
		for _, v := range php.Installed() {
			_ = sudo("systemctl", "disable", "--now", "php"+v+"-fpm") // a new package may re-enable it
		}
	}
	_ = sudo("systemctl", "disable", "--now", "redis-server")
	fmt.Println("Redis is ready. ForgeSites runs it while it is switched on.")
	return nil
}
