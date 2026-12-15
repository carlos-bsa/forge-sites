// Package snapshot saves and restores a site's local database as gzipped
// SQL files in <root>/snapshots/<site>. A snapshot is also taken by itself
// before a Pantheon pull replaces the database, so a pull can be undone.
package snapshot

import (
	"compress/gzip"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"

	"forgesites/internal/paths"
)

// DB is how to reach a site's database.
type DB struct {
	Name   string // database
	Host   string // 127.0.0.1:3306
	User   string
	Pass   string
	Client string // mariadb client binary; mariadb-dump sits beside it
}

// Snapshot is one saved file.
type Snapshot struct {
	File  string    `json:"file"` // base name
	Label string    `json:"label,omitempty"`
	Auto  bool      `json:"auto"` // taken by ForgeSites before a pull
	Time  time.Time `json:"time"`
	Size  int64     `json:"size"`
}

// KeepAuto is how many automatic snapshots are kept per site.
var KeepAuto = 5

const stamp = "20060102-150405"

var (
	fileRe  = regexp.MustCompile(`^(\d{8}-\d{6})(?:-(.+))?\.sql\.gz$`)
	labelRe = regexp.MustCompile(`[^A-Za-z0-9._-]+`)
)

// List returns a site's snapshots, newest first.
func List(root, site string) ([]Snapshot, error) {
	entries, err := os.ReadDir(paths.Snapshots(root, site))
	if errors.Is(err, os.ErrNotExist) {
		return []Snapshot{}, nil
	}
	if err != nil {
		return nil, err
	}
	out := []Snapshot{}
	for _, e := range entries {
		m := fileRe.FindStringSubmatch(e.Name())
		if m == nil {
			continue
		}
		t, err := time.ParseInLocation(stamp, m[1], time.Local)
		if err != nil {
			continue
		}
		info, err := e.Info()
		if err != nil {
			continue
		}
		label := m[2]
		auto := strings.HasPrefix(label, "auto-")
		out = append(out, Snapshot{File: e.Name(), Label: strings.TrimPrefix(label, "auto-"), Auto: auto, Time: t, Size: info.Size()})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].File > out[j].File })
	return out, nil
}

// Take dumps the database into a new snapshot. auto marks the ones ForgeSites
// takes by itself, of which only the newest KeepAuto stay.
func Take(root, site string, db DB, label string, auto bool) (Snapshot, error) {
	label = strings.Trim(labelRe.ReplaceAllString(label, "-"), "-")
	if len(label) > 60 {
		label = label[:60]
	}
	if auto {
		label = "auto-" + label
	}
	name := time.Now().Format(stamp)
	if label != "" {
		name += "-" + label
	}
	name += ".sql.gz"
	dir := paths.Snapshots(root, site)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return Snapshot{}, err
	}
	file := filepath.Join(dir, name)
	tmp := file + ".part"
	out, err := os.OpenFile(tmp, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
	if err != nil {
		return Snapshot{}, err
	}
	gz := gzip.NewWriter(out)
	host, port := split(db.Host)
	dump := exec.Command(dumpBin(db.Client), "--no-defaults", "--protocol=TCP", "--host="+host, "--port="+port,
		"--user="+db.User, "--single-transaction", "--quick", "--skip-lock-tables", "--routines",
		"--max-allowed-packet=1G", db.Name)
	dump.Env = append(os.Environ(), "MYSQL_PWD="+db.Pass)
	dump.Stdout = gz
	var errb strings.Builder
	dump.Stderr = &errb
	runErr := dump.Run()
	closeErr := gz.Close()
	if err := out.Close(); err == nil {
		err = closeErr
		if runErr == nil {
			runErr = err
		}
	}
	if runErr != nil {
		os.Remove(tmp)
		return Snapshot{}, fmt.Errorf("mariadb-dump: %v: %s", runErr, strings.TrimSpace(errb.String()))
	}
	if err := os.Rename(tmp, file); err != nil {
		return Snapshot{}, err
	}
	if auto {
		prune(root, site)
	}
	list, _ := List(root, site)
	for _, s := range list {
		if s.File == name {
			return s, nil
		}
	}
	return Snapshot{File: name}, nil
}

func prune(root, site string) {
	list, _ := List(root, site)
	kept := 0
	for _, s := range list {
		if !s.Auto {
			continue
		}
		kept++
		if kept > KeepAuto {
			os.Remove(filepath.Join(paths.Snapshots(root, site), s.File))
		}
	}
}

func check(name string) error {
	if !fileRe.MatchString(name) || strings.ContainsAny(name, `/\`) {
		return fmt.Errorf("invalid snapshot %q", name)
	}
	return nil
}

// Restore replaces the database with a snapshot.
func Restore(root, site string, db DB, name string) error {
	if err := check(name); err != nil {
		return err
	}
	f, err := os.Open(filepath.Join(paths.Snapshots(root, site), name))
	if err != nil {
		return err
	}
	defer f.Close()
	gz, err := gzip.NewReader(f)
	if err != nil {
		return err
	}
	host, port := split(db.Host)
	args := []string{"--no-defaults", "--protocol=TCP", "--host=" + host, "--port=" + port, "--user=" + db.User, "--max-allowed-packet=1G"}
	if err := run(db.Client, db.Pass, nil, append(args, "-e",
		fmt.Sprintf("DROP DATABASE IF EXISTS `%s`; CREATE DATABASE `%s` CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci;", db.Name, db.Name))...); err != nil {
		return err
	}
	return run(db.Client, db.Pass, gz, append(args, db.Name)...)
}

// Delete removes a snapshot.
func Delete(root, site, name string) error {
	if err := check(name); err != nil {
		return err
	}
	return os.Remove(filepath.Join(paths.Snapshots(root, site), name))
}

func dumpBin(client string) string {
	dir := filepath.Dir(client)
	for _, n := range []string{"mariadb-dump", "mysqldump"} {
		p := filepath.Join(dir, n)
		if _, err := os.Stat(p); err == nil {
			return p
		}
	}
	if p, err := exec.LookPath("mariadb-dump"); err == nil {
		return p
	}
	return "mysqldump"
}

func split(hp string) (string, string) {
	h, p, err := net.SplitHostPort(hp)
	if err != nil {
		return hp, "3306"
	}
	return h, p
}

func run(bin, pass string, stdin io.Reader, args ...string) error {
	cmd := exec.Command(bin, args...)
	cmd.Env = append(os.Environ(), "MYSQL_PWD="+pass)
	cmd.Stdin = stdin
	var errb strings.Builder
	cmd.Stderr = &errb
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("%v: %s", err, strings.TrimSpace(errb.String()))
	}
	return nil
}
