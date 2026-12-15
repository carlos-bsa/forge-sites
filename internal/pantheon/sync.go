package pantheon

import (
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"forgesites/internal/snapshot"
	"strings"
)

// PublicKey is the user's SSH public key file, preferring ed25519.
func PublicKey() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	for _, n := range []string{"id_ed25519.pub", "id_rsa.pub", "id_ecdsa.pub"} {
		p := filepath.Join(home, ".ssh", n)
		if _, err := os.Stat(p); err == nil {
			return p, nil
		}
	}
	return "", os.ErrNotExist
}

func keyMarker(root string) string { return filepath.Join(root, "terminus", "ssh-key-added") }

func keySum(pub string) string {
	data, err := os.ReadFile(pub)
	if err != nil {
		return ""
	}
	s := sha256.Sum256([]byte(strings.TrimSpace(string(data))))
	return hex.EncodeToString(s[:])
}

func keyMarked(root, pub string) bool {
	data, err := os.ReadFile(keyMarker(root))
	return err == nil && strings.TrimSpace(string(data)) == keySum(pub) && keySum(pub) != ""
}

// EnsureKey makes sure the logged-in account has an SSH key and adds it to
// that Pantheon account, once (force: again). Files move over SFTP, which
// needs it. With no key at all, it creates ~/.ssh/id_ed25519.
func EnsureKey(w io.Writer, root string, force bool) error {
	email, err := WhoAmI(root)
	if err != nil {
		return err
	}
	if email == "" {
		return errors.New("log in to Pantheon first")
	}
	pub := KeyFor(root, email)
	if pub == "" {
		home, _ := os.UserHomeDir()
		key := filepath.Join(home, ".ssh", "id_ed25519")
		if err := os.MkdirAll(filepath.Dir(key), 0o700); err != nil {
			return err
		}
		host, _ := os.Hostname()
		fmt.Fprintln(w, "Creating an SSH key for Pantheon:", key+".pub")
		out, err := exec.Command("ssh-keygen", "-q", "-t", "ed25519", "-N", "", "-C", "forgesites@"+host, "-f", key).CombinedOutput()
		if err != nil {
			return fmt.Errorf("ssh-keygen: %v: %s", err, strings.TrimSpace(string(out)))
		}
		pub = key + ".pub"
	}
	if !force && keyAddedTo(root, email, pub) {
		return nil
	}
	fmt.Fprintln(w, "Adding", pub, "to Pantheon account", email)
	if _, err := Output(root, "ssh-key:add", pub); err != nil && !strings.Contains(strings.ToLower(err.Error()), "already") {
		return err
	}
	sum := keySum(pub)
	updateAccounts(root, func(a *accountsFile) { a.Added[email] = sum })
	return nil
}

// Conn is an environment's SFTP and database addresses.
type Conn struct {
	SFTPUser, SFTPHost, SFTPPort       string
	DBUser, DBPass, DBHost, DBPort, DB string
	root                               string // for the account's SSH key
}

// Connection asks Terminus for an environment's connection details.
func Connection(root, siteEnv string) (Conn, error) {
	out, err := Output(root, "connection:info", siteEnv, "--format=json",
		"--fields=sftp_username,sftp_host,sftp_port,mysql_username,mysql_password,mysql_host,mysql_port,mysql_database")
	if err != nil {
		return Conn{}, err
	}
	var m map[string]any
	if err := json.Unmarshal([]byte(out), &m); err != nil {
		return Conn{}, fmt.Errorf("unexpected Terminus output: %s", shorten(out))
	}
	s := func(k string) string {
		if v, ok := m[k]; ok && v != nil {
			return fmt.Sprint(v)
		}
		return ""
	}
	c := Conn{root: root, SFTPUser: s("sftp_username"), SFTPHost: s("sftp_host"), SFTPPort: s("sftp_port"),
		DBUser: s("mysql_username"), DBPass: s("mysql_password"), DBHost: s("mysql_host"), DBPort: s("mysql_port"), DB: s("mysql_database")}
	if c.SFTPPort == "" {
		c.SFTPPort = "2222"
	}
	return c, nil
}

// Domains lists an environment's domains, the platform one
// (<env>-<site>.pantheonsite.io) first.
func Domains(root, siteEnv string) ([]string, error) {
	out, err := Output(root, "domain:list", siteEnv, "--format=json", "--fields=id,type")
	if err != nil {
		return nil, err
	}
	rows, err := jsonRows(out)
	if err != nil {
		return nil, err
	}
	var platform, custom []string
	for _, r := range rows {
		d := r["id"]
		if d == "" {
			continue
		}
		if r["type"] == "platform" || strings.HasSuffix(d, ".pantheonsite.io") {
			platform = append(platform, d)
		} else {
			custom = append(custom, d)
		}
	}
	return append(platform, custom...), nil
}

// Local is the site on this computer that a pull or push works on.
type Local struct {
	Name      string // ForgeSites site
	Dir       string // web root (docroot)
	WordPress bool
	Domain    string // acme.test
	Secure    bool
	DB        string
	DBHost    string // 127.0.0.1:3306
	DBUser    string
	DBPass    string
	DBClient  string // mariadb client binary
	PHP       string // the site's PHP CLI, for wp-cli
}

// FilesDir is where the site's uploaded files live locally.
func (l Local) FilesDir() string {
	if l.WordPress {
		return filepath.Join(l.Dir, "wp-content", "uploads")
	}
	return filepath.Join(l.Dir, "sites", "default", "files")
}

// Options choose what a pull or push moves.
type Options struct {
	Site, Env string
	DB, Files bool
	Backup    bool // pull: make a fresh backup first; push: back up the environment first
}

func (o Options) siteEnv() string { return o.Site + "." + o.Env }

func (o Options) check() error {
	return o.checkArgs()
}

// EnsureLogin logs back in with a saved token when Terminus is logged out.
func EnsureLogin(root string) error {
	if e, err := WhoAmI(root); err != nil || e != "" {
		return err
	}
	for _, saved := range SavedLogins() {
		if e, err := LoginSaved(root, saved); err == nil && e != "" {
			return nil
		}
	}
	return errors.New("Terminus isn't logged in to Pantheon; log in on ForgeSites' Pantheon page")
}

func (o Options) checkArgs() error {
	if !ValidName(o.Site) || !ValidName(o.Env) {
		return fmt.Errorf("invalid Pantheon site or environment %q", o.siteEnv())
	}
	if !o.DB && !o.Files {
		return errors.New("choose the database, the files, or both")
	}
	return nil
}

// Pull copies the environment's database and/or files to the local site.
func Pull(w io.Writer, root string, l Local, o Options) error {
	if err := o.check(); err != nil {
		return err
	}
	if err := EnsureLogin(root); err != nil {
		return err
	}
	useAccountFor(w, root, o.Site)
	if o.Files {
		if err := EnsureKey(w, root, false); err != nil {
			return err
		}
	}
	if o.DB {
		if err := pullDB(w, root, l, o); err != nil {
			return err
		}
	}
	if o.Files {
		c, err := Connection(root, o.siteEnv())
		if err != nil {
			return err
		}
		dest := l.FilesDir()
		if err := os.MkdirAll(dest, 0o755); err != nil {
			return err
		}
		fmt.Fprintf(w, "\n== Files: %s -> %s\n", o.siteEnv(), dest)
		if err := rsync(w, c, c.SFTPUser+"@"+c.SFTPHost+":files/", dest+"/"); err != nil {
			return err
		}
	}
	recordPull(root, l.Name, o)
	fmt.Fprintf(w, "\nPulled %s into %s.\n", o.siteEnv(), l.Name)
	return nil
}

func pullDB(w io.Writer, root string, l Local, o Options) error {
	if o.Backup {
		fmt.Fprintf(w, "== Making a fresh database backup on %s (usually a minute or two)\n", o.siteEnv())
		if err := streamWait(w, root, "Pantheon is still making the backup", "backup:create", o.siteEnv(), "--element=db"); err != nil {
			return err
		}
	}
	tmp, err := os.MkdirTemp("", "forgesites-pull-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmp)
	file := filepath.Join(tmp, "db.sql.gz")
	fmt.Fprintf(w, "== Downloading the latest database backup of %s\n", o.siteEnv())
	if err := getBackup(w, root, o.siteEnv(), file); err != nil {
		if !errors.Is(err, errNoBackup) || o.Backup {
			return err
		}
		// The environment has never been backed up: make one, then fetch it.
		fmt.Fprintf(w, "== %s has no database backup yet; making one now (usually a minute or two)\n", o.siteEnv())
		if err := streamWait(w, root, "Pantheon is still making the backup", "backup:create", o.siteEnv(), "--element=db"); err != nil {
			return err
		}
		fmt.Fprintf(w, "== Downloading the new backup\n")
		if err := getBackup(w, root, o.siteEnv(), file); err != nil {
			return err
		}
	}
	f, err := os.Open(file)
	if err != nil {
		return err
	}
	defer f.Close()
	st, _ := f.Stat()
	var size int64
	if st != nil {
		size = st.Size()
	}
	imp := newMeter(w, "Imported", size)
	gz, err := gzip.NewReader(meterReader{f, imp})
	if err != nil {
		return fmt.Errorf("the backup isn't a gzip file: %w", err)
	}
	if err := replaceDB(w, root, l, gz, "gunzip -c db.sql.gz", "before-pull-"+o.Env); err != nil {
		return err
	}
	imp.done()
	if l.WordPress {
		var pairs [][2]string
		url := ""
		// A multisite network: its own tables name every subsite's domain.
		if net, err := pullNetwork(w, l); err != nil {
			fmt.Fprintln(w, "! Couldn't move the multisite network to", l.Domain+":", err)
		} else if net != nil {
			url = l.Domain
			for _, p := range net {
				pairs = append(pairs, [2]string{"//" + p[0], "//" + p[1]})
				if !l.Secure {
					pairs = append(pairs, [2]string{"https://" + p[1], "http://" + p[1]})
				}
			}
		}
		domains, err := Domains(root, o.siteEnv())
		if err != nil {
			fmt.Fprintln(w, "! Couldn't list the environment's domains, so some links may still point there:", err)
		}
		for _, d := range domains {
			if d != l.Domain {
				pairs = append(pairs, [2]string{"//" + d, "//" + l.Domain})
			}
		}
		if !l.Secure {
			pairs = append(pairs, [2]string{"https://" + l.Domain, "http://" + l.Domain})
		}
		if err := searchReplace(w, root, l, pairs, url); err != nil {
			fmt.Fprintln(w, "! search-replace failed; the site works, but some links may still point to Pantheon:", err)
		}
	}
	return nil
}

// replaceDB saves a snapshot of the site's database (when it has tables),
// recreates it empty and imports dump into it. what names the dump in the
// output; label names the snapshot.
func replaceDB(w io.Writer, root string, l Local, dump io.Reader, what, label string) error {
	if ok, _ := dbExists(l); ok {
		fmt.Fprintf(w, "== Saving a snapshot of %s first (restore it from the site's Snapshots if something goes wrong)\n", l.DB)
		s, err := snapshot.Take(root, l.Name, l.SnapshotDB(), label, true)
		if err != nil {
			return fmt.Errorf("snapshot first: %w", err)
		}
		fmt.Fprintln(w, "Saved", s.File)
	}
	fmt.Fprintf(w, "== Replacing the local database %s\n", l.DB)
	host, port := splitHost(l.DBHost)
	local := dbArgs(host, port, l.DBUser)
	recreate := fmt.Sprintf("DROP DATABASE IF EXISTS `%s`; CREATE DATABASE `%s` CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci;", l.DB, l.DB)
	ShowCmd(w, filepath.Base(l.DBClient), append(local, "-e", recreate)...)
	if err := runDB(l.DBClient, l.DBPass, nil, nil, append(local, "-e", recreate)...); err != nil {
		return err
	}
	fmt.Fprintf(w, "$ %s | %s %s %s\n", what, filepath.Base(l.DBClient), strings.Join(local, " "), l.DB)
	if err := runDB(l.DBClient, l.DBPass, stripDefiners(dump), nil, append(local, l.DB)...); err != nil {
		return fmt.Errorf("import: %w", err)
	}
	return nil
}

// Push copies the local database and/or files to an environment. Live is
// never a target.
func Push(w io.Writer, root string, l Local, o Options) error {
	if err := o.check(); err != nil {
		return err
	}
	if o.Env == "live" {
		return errors.New("ForgeSites never pushes to live; push to dev, test or a multidev and deploy from Pantheon")
	}
	if err := EnsureLogin(root); err != nil {
		return err
	}
	useAccountFor(w, root, o.Site)
	if o.Files {
		if err := EnsureKey(w, root, false); err != nil {
			return err
		}
	}
	fmt.Fprintf(w, "== Waking %s\n", o.siteEnv())
	if err := Stream(w, root, "env:wake", o.siteEnv()); err != nil {
		return err
	}
	c, err := Connection(root, o.siteEnv())
	if err != nil {
		return err
	}
	if o.DB {
		if o.Backup {
			fmt.Fprintf(w, "== Backing up %s's database first\n", o.siteEnv())
			if err := streamWait(w, root, "Pantheon is still making the backup", "backup:create", o.siteEnv(), "--element=db"); err != nil {
				return err
			}
		}
		if err := pushDB(w, root, l, o, c); err != nil {
			return err
		}
	}
	if o.Files {
		src := l.FilesDir()
		if _, err := os.Stat(src); err != nil {
			return fmt.Errorf("no files to push: %s doesn't exist", src)
		}
		fmt.Fprintf(w, "\n== Files: %s -> %s\n", src, o.siteEnv())
		if err := rsync(w, c, src+"/", c.SFTPUser+"@"+c.SFTPHost+":files/"); err != nil {
			return err
		}
	}
	fmt.Fprintf(w, "== Clearing %s's cache\n", o.siteEnv())
	_ = Stream(w, root, "env:clear-cache", o.siteEnv())
	fmt.Fprintf(w, "\nPushed %s to %s.\n", l.Name, o.siteEnv())
	return nil
}

func pushDB(w io.Writer, root string, l Local, o Options, c Conn) error {
	if c.DBHost == "" || c.DBUser == "" {
		return errors.New("Terminus didn't give the environment's database address")
	}
	fmt.Fprintf(w, "== Copying the local database %s to %s\n", l.DB, o.siteEnv())
	dump := filepath.Join(filepath.Dir(l.DBClient), "mariadb-dump")
	if _, err := os.Stat(dump); err != nil {
		dump = filepath.Join(filepath.Dir(l.DBClient), "mysqldump")
	}
	host, port := splitHost(l.DBHost)
	pr, pw := io.Pipe()
	dumpCmd := exec.Command(dump, append(dbArgs(host, port, l.DBUser),
		"--single-transaction", "--quick", "--skip-lock-tables", "--no-tablespaces", "--routines", l.DB)...)
	dumpCmd.Env = append(os.Environ(), "MYSQL_PWD="+l.DBPass)
	dumpCmd.Stdout = pw
	var dumpErr strings.Builder
	dumpCmd.Stderr = &dumpErr
	if err := dumpCmd.Start(); err != nil {
		return err
	}
	go func() { pw.CloseWithError(dumpCmd.Wait()) }()
	remote := dbArgs(c.DBHost, c.DBPort, c.DBUser)
	fmt.Fprintf(w, "$ %s %s | %s %s %s\n", filepath.Base(dump), strings.Join(dumpCmd.Args[1:], " "),
		filepath.Base(l.DBClient), strings.Join(remote, " "), c.DB)
	if err := runDB(l.DBClient, c.DBPass, pr, nil, append(remote, c.DB)...); err != nil {
		return fmt.Errorf("copy: %v %s", err, strings.TrimSpace(dumpErr.String()))
	}
	fmt.Fprintln(w, "Database copied.")
	if l.WordPress {
		domains, err := Domains(root, o.siteEnv())
		if err != nil || len(domains) == 0 {
			fmt.Fprintln(w, "! Couldn't find the environment's domain, so links still point to", l.Domain)
			return nil
		}
		target := domains[0]
		pairs := [][2]string{{l.Domain, target}}
		var extra []string
		if net, err := pushNetwork(w, l, c, target); err != nil {
			fmt.Fprintln(w, "! Couldn't move the multisite network to", target+":", err)
		} else if net != nil {
			pairs, extra = net, []string{"--url=" + target}
		}
		for _, p := range pairs {
			args := append([]string{"remote:wp", o.siteEnv(), "--", "search-replace", "//" + p[0], "//" + p[1],
				"--all-tables-with-prefix", "--skip-columns=guid", "--precise"}, extra...)
			fmt.Fprintf(w, "== search-replace on %s: //%s -> //%s\n", o.siteEnv(), p[0], p[1])
			if err := Stream(w, root, args...); err != nil {
				fmt.Fprintln(w, "!", err)
			}
			if !l.Secure {
				_ = Stream(w, root, append([]string{"remote:wp", o.siteEnv(), "--", "search-replace", "http://" + p[1], "https://" + p[1],
					"--all-tables-with-prefix", "--skip-columns=guid", "--precise"}, extra...)...)
			}
		}
	}
	return nil
}

func searchReplace(w io.Writer, root string, l Local, pairs [][2]string, url string) error {
	if len(pairs) == 0 {
		return nil
	}
	wp, own := WPBin(root)
	if wp == "" {
		return errors.New("wp-cli isn't installed; press Update on the Pantheon page")
	}
	for _, p := range pairs {
		fmt.Fprintf(w, "== search-replace %s -> %s\n", p[0], p[1])
		args := []string{"search-replace", p[0], p[1],
			"--all-tables-with-prefix", "--skip-columns=guid", "--precise", "--skip-plugins", "--skip-themes",
			"--report-changed-only", "--path=" + l.Dir}
		if url != "" {
			args = append(args, "--url="+url) // multisite: which network to load
		}
		cmd := exec.Command(wp, args...)
		if own {
			cmd = exec.Command(l.PHP, append([]string{wp}, args...)...)
		}
		cmd.Dir = l.Dir
		ShowCmd(w, "wp", args...)
		cmd.Stdout, cmd.Stderr = w, w
		if err := cmd.Run(); err != nil {
			return err
		}
	}
	return nil
}

func rsync(w io.Writer, c Conn, src, dest string) error {
	if c.SFTPUser == "" || c.SFTPHost == "" {
		return errors.New("Terminus didn't give the environment's SFTP address")
	}
	ssh := "ssh -p " + c.SFTPPort + " -o StrictHostKeyChecking=accept-new -o BatchMode=yes -o ConnectTimeout=30" + sshOpts(c.root)
	cmd := exec.Command("rsync", "-rlz", "--size-only", "--ipv4", "--human-readable", "--info=stats1,progress2",
		"--exclude=.DS_Store", "-e", ssh, src, dest)
	ShowCmd(w, "rsync", cmd.Args[1:]...)
	cmd.Stdout, cmd.Stderr = w, w
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("rsync: %v", err)
	}
	return nil
}

func splitHost(hp string) (string, string) {
	h, p, err := net.SplitHostPort(hp)
	if err != nil {
		return hp, "3306"
	}
	return h, p
}

func dbArgs(host, port, user string) []string {
	return []string{"--no-defaults", "--protocol=TCP", "--host=" + host, "--port=" + port, "--user=" + user,
		"--max-allowed-packet=1G"}
}

// runDB runs the mariadb client with the password in MYSQL_PWD.
func runDB(bin, pass string, stdin io.Reader, stdout io.Writer, args ...string) error {
	cmd := exec.CommandContext(context.Background(), bin, args...)
	cmd.Env = append(os.Environ(), "MYSQL_PWD="+pass)
	cmd.Stdin, cmd.Stdout = stdin, stdout
	var errb strings.Builder
	cmd.Stderr = &errb
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("%v: %s", err, strings.TrimSpace(errb.String()))
	}
	return nil
}

// SnapshotDB is the site's database for snapshots.
func (l Local) SnapshotDB() snapshot.DB {
	return snapshot.DB{Name: l.DB, Host: l.DBHost, User: l.DBUser, Pass: l.DBPass, Client: l.DBClient}
}

// dbExists reports whether the local database is there (and has tables).
func dbExists(l Local) (bool, error) {
	host, port := splitHost(l.DBHost)
	var out strings.Builder
	err := runDB(l.DBClient, l.DBPass, nil, &out, append(dbArgs(host, port, l.DBUser), "-N", "-e",
		fmt.Sprintf("SELECT COUNT(*) FROM information_schema.tables WHERE table_schema='%s'", l.DB))...)
	if err != nil {
		return false, err
	}
	return strings.TrimSpace(out.String()) != "0", nil
}
