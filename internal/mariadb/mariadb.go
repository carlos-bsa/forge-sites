// Package mariadb runs one MariaDB server for every site.
//
// Like PHP's ondrej builds, the server is a normal binary started by the
// daemon as the user, with its own config and data directory under the
// SiteMan data folder. A release can come from two places:
//
//   - a tarball from mariadb.org unpacked into <root>/mariadb/<version>
//     (`siteman db install`), so each version lives side by side;
//   - the system's own mariadb-server (apt), when its version matches, which
//     is what "Import" uses for teammates who already run MariaDB.
//
// Root on 127.0.0.1 has no password, as in most local tools. Each site gets
// its own database, created when the server is up.
package mariadb

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"siteman/internal/paths"
	"siteman/internal/supervisor"
)

// SystemBase is the base directory of the apt install. Tests move it.
var SystemBase = "/usr"

// Release is one usable MariaDB install.
type Release struct {
	Version string // "10.6"
	Base    string // basedir: share/, lib/ ... live under it
	Server  string // mariadbd
	Install string // mariadb-install-db
	Client  string // mariadb
	Admin   string // mariadb-admin
	System  bool   // from apt rather than a SiteMan download
}

// Find returns the release for version ("10.6"): a SiteMan download first,
// then the system install if its version matches.
func Find(root, version string) (Release, error) {
	dir := paths.MariaDB(root, version)
	if r, ok := fromDir(dir, version); ok {
		return r, nil
	}
	if r, ok := fromDir(SystemBase, version); ok {
		if got := serverVersion(r.Server); got == version {
			r.System = true
			return r, nil
		}
	}
	return Release{}, fmt.Errorf("MariaDB %s is not installed; run `siteman db install %s`", version, version)
}

// FindSystem returns the apt install, whatever its version.
func FindSystem() (Release, error) {
	r, ok := fromDir(SystemBase, "")
	if !ok {
		return Release{}, errors.New("no system MariaDB")
	}
	r.Version, r.System = serverVersion(r.Server), true
	if r.Version == "" {
		return Release{}, errors.New("system MariaDB: unknown version")
	}
	return r, nil
}

// fromDir finds the binaries in a tarball layout (bin/, scripts/) or the apt
// layout (sbin/, bin/).
func fromDir(base, version string) (Release, bool) {
	pick := func(names ...string) string {
		for _, n := range names {
			p := filepath.Join(base, n)
			if st, err := os.Stat(p); err == nil && !st.IsDir() {
				return p
			}
		}
		return ""
	}
	r := Release{
		Version: version, Base: base,
		Server:  pick("bin/mariadbd", "sbin/mariadbd", "bin/mysqld", "sbin/mysqld"),
		Install: pick("scripts/mariadb-install-db", "bin/mariadb-install-db", "scripts/mysql_install_db", "bin/mysql_install_db"),
		Client:  pick("bin/mariadb", "bin/mysql"),
		Admin:   pick("bin/mariadb-admin", "bin/mysqladmin"),
	}
	return r, r.Server != "" && r.Install != "" && r.Client != ""
}

var versionRe = regexp.MustCompile(`Ver (\d+\.\d+)\.\d+-MariaDB`)

// serverVersion returns "10.11" from `mariadbd --version`, "" if unknown.
func serverVersion(bin string) string {
	out, err := exec.Command(bin, "--version").Output()
	if err != nil {
		return ""
	}
	if m := versionRe.FindSubmatch(out); m != nil {
		return string(m[1])
	}
	return ""
}

// Socket is the server's unix socket.
func Socket(root string) string { return filepath.Join(paths.Run(root), "mariadb.sock") }

// DataDir is where a version keeps its databases.
func DataDir(root, version string) string { return paths.MariaDBData(root, version) }

// cnf is the whole server config; --no-defaults style, nothing from /etc.
func cnf(root string, r Release, port int) string {
	data := DataDir(root, r.Version)
	var b strings.Builder
	fmt.Fprintf(&b, "# Managed by SiteMan. Regenerated on every start.\n[mariadbd]\n")
	fmt.Fprintf(&b, "basedir = %s\ndatadir = %s\nsocket = %s\n", r.Base, data, Socket(root))
	fmt.Fprintf(&b, "port = %d\nbind-address = 127.0.0.1\n", port)
	fmt.Fprintf(&b, "pid-file = %s\nlog-error = %s\n",
		filepath.Join(paths.Run(root), "mariadb.pid"), filepath.Join(paths.Logs(root), "mariadb.log"))
	b.WriteString("character-set-server = utf8mb4\ncollation-server = utf8mb4_unicode_ci\n")
	b.WriteString("max_allowed_packet = 256M\ninnodb_buffer_pool_size = 256M\nskip-name-resolve\n")
	if os.Geteuid() == 0 {
		b.WriteString("user = root\n")
	}
	return b.String()
}

func cnfPath(root, version string) string {
	return filepath.Join(root, "conf", "mariadb-"+version+".cnf")
}

// Prepare writes the config, initialises the data directory the first time,
// and returns the supervisor spec that runs the server.
func Prepare(root, version string, port int) (supervisor.Spec, error) {
	r, err := Find(root, version)
	if err != nil {
		return supervisor.Spec{}, err
	}
	conf := cnfPath(root, version)
	for _, d := range []string{filepath.Dir(conf), paths.Run(root), paths.Logs(root)} {
		if err := os.MkdirAll(d, 0o700); err != nil {
			return supervisor.Spec{}, err
		}
	}
	if err := os.WriteFile(conf, []byte(cnf(root, r, port)), 0o600); err != nil {
		return supervisor.Spec{}, err
	}
	if err := initData(root, r, conf); err != nil {
		return supervisor.Spec{}, err
	}
	return supervisor.Spec{
		Name:    "mariadb",
		Path:    r.Server,
		Args:    []string{"--defaults-file=" + conf},
		LogFile: filepath.Join(paths.Logs(root), "mariadb.out"),
	}, nil
}

// initData runs mariadb-install-db once per version.
func initData(root string, r Release, conf string) error {
	data := DataDir(root, r.Version)
	if _, err := os.Stat(filepath.Join(data, "mysql")); err == nil {
		return nil
	}
	if err := os.MkdirAll(data, 0o700); err != nil {
		return err
	}
	args := []string{"--defaults-file=" + conf, "--basedir=" + r.Base, "--datadir=" + data,
		"--auth-root-authentication-method=normal", "--skip-test-db"}
	if os.Geteuid() == 0 {
		args = append(args, "--user=root")
	}
	cmd := exec.Command(r.Install, args...)
	cmd.Dir = r.Base // the tarball's script finds its files relative to here
	out, err := cmd.CombinedOutput()
	if err != nil {
		_ = os.RemoveAll(data) // so the next start tries again from scratch
		return fmt.Errorf("initialise MariaDB %s: %v\n%s", r.Version, err, tail(out, 15))
	}
	return nil
}

// Client runs SQL against the running server over its socket.
type Client struct {
	Bin    string // the mariadb client
	Socket string
}

// NewClient returns a client for the server a release runs.
func NewClient(root string, r Release) Client { return Client{Bin: r.Client, Socket: Socket(root)} }

// Exec runs SQL as root.
func (c Client) Exec(ctx context.Context, sql string) (string, error) {
	cmd := exec.CommandContext(ctx, c.Bin, "--no-defaults", "--user=root", "--socket="+c.Socket,
		"--batch", "--skip-column-names", "-e", sql)
	var out, errb bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errb
	if err := cmd.Run(); err != nil {
		return "", fmt.Errorf("mariadb: %v: %s", err, strings.TrimSpace(errb.String()))
	}
	return out.String(), nil
}

// Ready reports whether the server answers.
func (c Client) Ready(ctx context.Context) bool {
	_, err := c.Exec(ctx, "SELECT 1")
	return err == nil
}

// WaitReady waits up to timeout for the server to answer.
func (c Client) WaitReady(timeout time.Duration) error {
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		ok := c.Ready(ctx)
		cancel()
		if ok {
			return nil
		}
		time.Sleep(300 * time.Millisecond)
	}
	return errors.New("MariaDB did not start; see logs/mariadb.log")
}

// Bootstrap lets root log in over TCP from 127.0.0.1 and ::1 without a
// password, which WordPress's DB_HOST=127.0.0.1 needs. Safe to run again.
func (c Client) Bootstrap(ctx context.Context) error {
	var b strings.Builder
	for _, host := range []string{"127.0.0.1", "::1", "localhost"} {
		fmt.Fprintf(&b, "CREATE USER IF NOT EXISTS 'root'@'%s' IDENTIFIED BY '';", host)
		fmt.Fprintf(&b, "GRANT ALL PRIVILEGES ON *.* TO 'root'@'%s' WITH GRANT OPTION;", host)
	}
	_, err := c.Exec(ctx, b.String())
	return err
}

var dbName = regexp.MustCompile(`^[A-Za-z0-9_]{1,64}$`)

// ValidDBName reports whether name is a safe database name.
func ValidDBName(name string) bool { return dbName.MatchString(name) }

// DefaultDBName is a site's database when none is set: "my-site" -> "my_site".
func DefaultDBName(site string) string { return strings.ReplaceAll(site, "-", "_") }

// EnsureDatabase creates a database if it does not exist.
func (c Client) EnsureDatabase(ctx context.Context, name string) error {
	if !ValidDBName(name) {
		return fmt.Errorf("invalid database name %q", name)
	}
	_, err := c.Exec(ctx, "CREATE DATABASE IF NOT EXISTS `"+name+"` CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci")
	return err
}

// Databases lists the user databases.
func (c Client) Databases(ctx context.Context) ([]string, error) {
	out, err := c.Exec(ctx, "SHOW DATABASES")
	if err != nil {
		return nil, err
	}
	var dbs []string
	for _, l := range strings.Split(strings.TrimSpace(out), "\n") {
		switch l {
		case "", "information_schema", "mysql", "performance_schema", "sys":
			continue
		}
		dbs = append(dbs, l)
	}
	return dbs, nil
}

func tail(b []byte, n int) string {
	lines := strings.Split(strings.TrimSpace(string(b)), "\n")
	if len(lines) > n {
		lines = lines[len(lines)-n:]
	}
	return strings.Join(lines, "\n")
}
