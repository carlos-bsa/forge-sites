package pantheon

// Importing a database into a site from somewhere other than Pantheon: a
// Lando app's database container, a database on a MariaDB/MySQL server, or a
// .sql / .sql.gz file. It lives here because it shares the pull's steps:
// snapshot first, replace the database, then point WordPress at .test.

import (
	"bufio"
	"bytes"
	"compress/gzip"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"

	"forgesites/internal/lando"
	"forgesites/internal/multisite"
)

// Source is where an import's database comes from. Exactly one of Lando,
// LocalDB, Server or File is set.
type Source struct {
	Lando   bool   // the Lando app in the site's folder
	LocalDB string // a database on this computer's MariaDB (read as root)
	Server  string // host:port of another server
	User    string
	Pass    string
	DB      string // database on Server
	File    string // .sql or .sql.gz
	// WPEngine is a WP Engine install, read with Key over its SSH gateway.
	WPEngine string
	Key      string
}

func (s Source) String() string {
	switch {
	case s.Lando:
		return "the Lando app"
	case s.LocalDB != "":
		return "database " + s.LocalDB + " on this computer"
	case s.Server != "":
		return "database " + s.DB + " on " + s.Server
	case s.WPEngine != "":
		return "WP Engine install " + s.WPEngine
	}
	return filepath.Base(s.File)
}

// Import replaces the site's database with src's, after a snapshot, and for
// WordPress moves its URLs (and a multisite network's domains) to .test.
func Import(w io.Writer, root string, l Local, src Source) error {
	dump, what, wait, err := open(w, l, src)
	if err != nil {
		return err
	}
	m := newMeter(w, "Imported", 0)
	err = replaceDB(w, root, l, meterReader{dump, m}, what, "before-import")
	dump.Close()
	if werr := wait(); err == nil && werr != nil {
		err = werr
	}
	if err != nil {
		return err
	}
	m.done()
	if !l.WordPress {
		return nil
	}
	var extra []string
	if src.WPEngine != "" {
		extra = wpeHosts(src.WPEngine)
	}
	return importURLs(w, root, l, extra...)
}

// importURLs points an imported WordPress database at the site's .test
// address: the network's domains first (multisite), then the old home URL.
// extra are more hosts the site was reachable at (WP Engine's own names).
func importURLs(w io.Writer, root string, l Local, extra ...string) error {
	var pairs [][2]string
	url := ""
	net, err := pullNetwork(w, l)
	if err != nil {
		fmt.Fprintln(w, "! Couldn't move the multisite network to", l.Domain+":", err)
	}
	for _, p := range net {
		url = l.Domain
		pairs = append(pairs, [2]string{"//" + p[0], "//" + p[1]})
	}
	if net == nil {
		old, err := oldHome(l)
		if err != nil {
			fmt.Fprintln(w, "! Couldn't read the old site address:", err)
		}
		if old != "" && old != l.Domain {
			fmt.Fprintf(w, "== The imported site was at %s; moving it to %s\n", old, l.Domain)
			pairs = append(pairs, [2]string{"//" + old, "//" + l.Domain})
		}
		for _, h := range extra {
			if h != old && h != l.Domain {
				pairs = append(pairs, [2]string{"//" + h, "//" + l.Domain})
			}
		}
	}
	scheme := map[bool][2]string{true: {"http://", "https://"}, false: {"https://", "http://"}}[l.Secure]
	pairs = append(pairs, [2]string{scheme[0] + l.Domain, scheme[1] + l.Domain})
	for _, p := range net {
		pairs = append(pairs, [2]string{scheme[0] + p[1], scheme[1] + p[1]})
	}
	if err := searchReplace(w, root, l, pairs, url); err != nil {
		fmt.Fprintln(w, "! search-replace failed; the site works, but some links may still point to the old address:", err)
	}
	return nil
}

// oldHome is the host in the imported options table's home (or siteurl).
func oldHome(l Local) (string, error) {
	prefix := multisite.Read(l.Dir).Prefix
	if !multisite.ValidPrefix(prefix) {
		prefix = "wp_"
	}
	host, port := splitHost(l.DBHost)
	var out bytes.Buffer
	q := "SELECT option_value FROM `" + prefix + "options` WHERE option_name IN ('home','siteurl') ORDER BY option_name='home' DESC LIMIT 1"
	if err := runDB(l.DBClient, l.DBPass, nil, &out, append(dbArgs(host, port, l.DBUser), "-N", "-e", q, l.DB)...); err != nil {
		return "", err
	}
	return hostOf(strings.TrimSpace(out.String())), nil
}

// hostOf is "a.com:8080" for "https://a.com:8080/blog".
func hostOf(u string) string {
	u = strings.TrimSpace(u)
	if i := strings.Index(u, "://"); i >= 0 {
		u = u[i+3:]
	}
	if i := strings.IndexAny(u, "/?#"); i >= 0 {
		u = u[:i]
	}
	return u
}

// open starts reading src's dump. wait reports how the dump program ended.
func open(w io.Writer, l Local, src Source) (r io.ReadCloser, what string, wait func() error, err error) {
	none := func() error { return nil }
	switch {
	case src.File != "":
		f, err := os.Open(src.File)
		if err != nil {
			return nil, "", nil, err
		}
		br := bufio.NewReaderSize(f, 1<<16)
		if head, _ := br.Peek(2); len(head) == 2 && head[0] == 0x1f && head[1] == 0x8b {
			gz, err := gzip.NewReader(br)
			if err != nil {
				f.Close()
				return nil, "", nil, err
			}
			return readCloser{gz, f}, "gunzip -c " + filepath.Base(src.File), none, nil
		}
		return readCloser{br, f}, "cat " + filepath.Base(src.File), none, nil
	case src.Lando:
		c, stop, err := landoDB(w, l)
		if err != nil {
			return nil, "", nil, err
		}
		cmd := exec.Command("docker", "exec", c, "sh", "-c", landoDumpScript)
		r, wait, err := startDump(cmd)
		if err != nil {
			stop()
			return nil, "", nil, err
		}
		return r, "docker exec " + c + " mariadb-dump", func() error { err := wait(); stop(); return err }, nil
	case src.LocalDB != "":
		if !validDBName(src.LocalDB) {
			return nil, "", nil, fmt.Errorf("invalid database name %q", src.LocalDB)
		}
		if src.LocalDB == l.DB {
			return nil, "", nil, errors.New("that's this site's own database")
		}
		cmd := exec.Command(dumpTool(l.DBClient), "--single-transaction", "--quick", "--routines", "--triggers", "--", src.LocalDB)
		r, wait, err := startDump(cmd)
		return r, filepath.Base(cmd.Path) + " " + src.LocalDB, wait, err
	case src.WPEngine != "":
		if !ValidInstall(src.WPEngine) || src.Key == "" {
			return nil, "", nil, fmt.Errorf("invalid WP Engine install %q", src.WPEngine)
		}
		return wpeDump(src.WPEngine, src.Key)
	case src.Server != "":
		if !validDBName(src.DB) {
			return nil, "", nil, fmt.Errorf("invalid database name %q", src.DB)
		}
		host, port := splitHost(src.Server)
		args := append(dbArgs(host, port, src.User), "--single-transaction", "--quick", "--", src.DB)
		cmd := exec.Command(dumpTool(l.DBClient), args...)
		cmd.Env = append(os.Environ(), "MYSQL_PWD="+src.Pass)
		r, wait, err := startDump(cmd)
		return r, filepath.Base(cmd.Path) + " --host=" + host + " --port=" + port + " " + src.DB, wait, err
	}
	return nil, "", nil, errors.New("pick where the database comes from")
}

type readCloser struct {
	io.Reader
	c io.Closer
}

func (r readCloser) Close() error { return r.c.Close() }

// startDump runs a dump program and returns its output; wait reports a
// failure with the program's error output.
func startDump(cmd *exec.Cmd) (io.ReadCloser, func() error, error) {
	var errb bytes.Buffer
	cmd.Stderr = &errb
	out, err := cmd.StdoutPipe()
	if err != nil {
		return nil, nil, err
	}
	if err := cmd.Start(); err != nil {
		return nil, nil, err
	}
	return out, func() error {
		if err := cmd.Wait(); err != nil {
			return fmt.Errorf("%s: %v: %s", filepath.Base(cmd.Path), err, strings.TrimSpace(errb.String()))
		}
		return nil
	}, nil
}

func dumpTool(client string) string {
	dir := filepath.Dir(client)
	for _, n := range []string{"mariadb-dump", "mysqldump"} {
		if p := filepath.Join(dir, n); fileExists(p) {
			return p
		}
		if p, err := exec.LookPath(n); err == nil {
			return p
		}
	}
	return "mysqldump"
}

func fileExists(p string) bool { _, err := os.Stat(p); return err == nil }

var dbNameRe = regexp.MustCompile(`^[A-Za-z0-9_$-]{1,64}$`)

func validDBName(s string) bool { return dbNameRe.MatchString(s) }

// landoDumpScript runs inside a Lando database container. Lando's images
// (Bitnami) name the login MARIADB_* or MYSQL_*.
const landoDumpScript = `u="${MARIADB_USER:-${MYSQL_USER:-root}}"
p="${MARIADB_PASSWORD:-${MYSQL_PASSWORD:-${MARIADB_ROOT_PASSWORD:-$MYSQL_ROOT_PASSWORD}}}"
d="${MARIADB_DATABASE:-$MYSQL_DATABASE}"
PATH="$PATH:/opt/bitnami/mariadb/bin:/opt/bitnami/mysql/bin"
dump=$(command -v mariadb-dump || command -v mysqldump)
[ -n "$dump" ] || { echo "no mysqldump in the Lando database container" >&2; exit 1; }
[ -n "$d" ] || { echo "the Lando database container doesn't say which database it has" >&2; exit 1; }
MYSQL_PWD="$p" exec "$dump" -u"$u" --single-transaction --quick "$d"`

// definerRe matches DEFINER=`user`@`host` in a dump. Importing a view,
// trigger or routine owned by a user that doesn't exist here needs SUPER,
// which ForgeSites' user doesn't have, so imports drop it.
var definerRe = regexp.MustCompile("DEFINER=(`[^`]*`|'[^']*'|[^@ ]+)@(`[^`]*`|'[^']*'|[^ */]+)\\s*")

// stripDefiners removes DEFINER clauses from a dump as it streams.
func stripDefiners(r io.Reader) io.Reader {
	pr, pw := io.Pipe()
	go func() {
		br := bufio.NewReaderSize(r, 1<<20)
		for {
			line, err := br.ReadBytes('\n')
			if len(line) > 0 {
				if bytes.Contains(line, []byte("DEFINER")) {
					line = definerRe.ReplaceAll(line, nil)
				}
				if _, werr := pw.Write(line); werr != nil {
					return
				}
			}
			if err != nil {
				if err == io.EOF {
					err = nil
				}
				pw.CloseWithError(err)
				return
			}
		}
	}()
	return pr
}

// landoDB finds the Lando app's database container, starting it when it is
// stopped (stop puts it back the way it was).
func landoDB(w io.Writer, l Local) (string, func(), error) {
	list, err := lando.Containers()
	if err != nil {
		return "", nil, err
	}
	c, err := lando.DBContainer(list, l.Dir)
	if err != nil {
		return "", nil, err
	}
	stop := func() {}
	if !c.Running() {
		fmt.Fprintf(w, "== Starting Lando's database container %s (it's stopped again afterwards)\n", c.Name)
		if err := lando.Start(c.Name); err != nil {
			return "", nil, err
		}
		stop = func() { _ = lando.Stop(c.Name) }
		if err := lando.WaitDB(c.Name); err != nil {
			stop()
			return "", nil, err
		}
	}
	fmt.Fprintf(w, "== Exporting the database from Lando (%s)\n", c.Name)
	return c.Name, stop, nil
}
