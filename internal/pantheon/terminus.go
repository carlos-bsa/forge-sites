// Package pantheon pulls and pushes a site's database and files to and from
// Pantheon with Terminus, Pantheon's own CLI, and keeps Terminus itself
// installed and logged in.
//
// Terminus is one PHAR from its GitHub releases, kept in <root>/terminus and
// run with an installed PHP CLI (it needs 8.1 or later). Its login (a machine
// token) is Terminus's own, in ~/.terminus. wp-cli sits beside it in
// <root>/wp-cli for the search-replace after a WordPress pull. Files move with
// rsync over Pantheon's SFTP (port 2222), with an SSH key SiteMan creates and
// adds to the Pantheon account through Terminus.
package pantheon

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"

	"siteman/internal/php"
)

// Download addresses. Tests point them elsewhere.
var (
	TerminusURL = "https://github.com/pantheon-systems/terminus/releases/latest/download/terminus.phar"
	WPCLIURL    = "https://raw.githubusercontent.com/wp-cli/builds/gh-pages/phar/wp-cli.phar"
)

// Phar is SiteMan's copy of Terminus.
func Phar(root string) string { return filepath.Join(root, "terminus", "terminus.phar") }

// WPCLI is SiteMan's copy of wp-cli.
func WPCLI(root string) string { return filepath.Join(root, "wp-cli", "wp-cli.phar") }

// NeededExtensions are the PHP extensions Terminus needs beyond the core ones.
var NeededExtensions = []string{"curl", "xml", "mbstring"}

// PHP picks the PHP CLI that runs Terminus: a version Terminus supports,
// preferring the well-trodden ones.
func PHP() (bin, version string, err error) {
	for _, v := range []string{"8.3", "8.2", "8.4", "8.1", "8.5"} {
		if st, err := os.Stat(php.CLI(v)); err == nil && !st.IsDir() {
			return php.CLI(v), v, nil
		}
	}
	return "", "", errors.New("Terminus needs PHP 8.1 or later; install one from the PHP page")
}

// MissingExtensions lists NeededExtensions the PHP doesn't load.
func MissingExtensions(phpBin string) []string {
	out, err := exec.Command(phpBin, "-m").Output()
	if err != nil {
		return NeededExtensions
	}
	have := map[string]bool{}
	for _, l := range strings.Split(strings.ToLower(string(out)), "\n") {
		have[strings.TrimSpace(l)] = true
	}
	var missing []string
	for _, e := range NeededExtensions {
		probe := e
		if e == "xml" {
			probe = "dom"
		}
		if !have[probe] {
			missing = append(missing, e)
		}
	}
	return missing
}

// Installed reports whether SiteMan's Terminus is there.
func Installed(root string) bool {
	st, err := os.Stat(Phar(root))
	return err == nil && st.Size() > 0
}

// Command builds a Terminus command, as typed (it may ask questions).
func Command(ctx context.Context, root string, args ...string) (*exec.Cmd, error) {
	if !Installed(root) {
		return nil, errors.New("Terminus isn't installed; install it from SiteMan's Pantheon page")
	}
	bin, _, err := PHP()
	if err != nil {
		return nil, err
	}
	full := append([]string{"-d", "error_reporting=E_ALL&~E_DEPRECATED", Phar(root)}, args...)
	cmd := exec.CommandContext(ctx, bin, full...)
	cmd.Env = append(os.Environ(), "TERMINUS_HIDE_UPDATE_MESSAGE=1", "TERMINUS_HIDE_GIT_MODE_WARNING=1")
	return cmd, nil
}

// Output runs Terminus and returns its stdout, with stderr in the error.
func Output(root string, args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	cmd, err := Command(ctx, root, quiet(args)...)
	if err != nil {
		return "", err
	}
	var out, errb bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errb
	if err := cmd.Run(); err != nil {
		msg := strings.TrimSpace(errb.String())
		if msg == "" {
			msg = strings.TrimSpace(out.String())
		}
		return "", fmt.Errorf("terminus %s: %s", args[0], cleanMsg(msg, err))
	}
	return out.String(), nil
}

// Stream runs Terminus with its output (both streams) going to w.
func Stream(w io.Writer, root string, args ...string) error {
	cmd, err := Command(context.Background(), root, quiet(args)...)
	if err != nil {
		return err
	}
	cmd.Stdout, cmd.Stderr = w, w
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("terminus %s failed: %v", args[0], err)
	}
	return nil
}

// quiet stops Terminus from asking questions or coloring its output. Args
// after "--" go to a remote command, so the flags go before it.
func quiet(args []string) []string {
	flags := []string{"--no-interaction", "--no-ansi"}
	for i, a := range args {
		if a == "--" {
			return append(append(append([]string{}, args[:i]...), flags...), args[i:]...)
		}
	}
	return append(append([]string{}, args...), flags...)
}

func cleanMsg(msg string, err error) string {
	msg = strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(msg), "[error]"))
	if msg == "" {
		return err.Error()
	}
	return msg
}

// Install downloads Terminus and wp-cli into SiteMan's data folder.
func Install(client *http.Client, root string, w io.Writer) error {
	if w == nil {
		w = io.Discard
	}
	if _, _, err := PHP(); err != nil {
		return err
	}
	for _, f := range []struct{ name, url, dest string }{
		{"Terminus", TerminusURL, Phar(root)},
		{"wp-cli", WPCLIURL, WPCLI(root)},
	} {
		fmt.Fprintf(w, "Downloading %s (%s)\n", f.name, f.url)
		if err := download(client, f.url, f.dest); err != nil {
			return fmt.Errorf("download %s: %w", f.name, err)
		}
	}
	v, err := Version(root)
	if err != nil {
		return err
	}
	fmt.Fprintf(w, "Terminus %s installed in %s\n", v, Phar(root))
	return nil
}

func download(client *http.Client, url, dest string) error {
	resp, err := client.Get(url)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return errors.New(resp.Status)
	}
	if err := os.MkdirAll(filepath.Dir(dest), 0o700); err != nil {
		return err
	}
	tmp := dest + ".new"
	out, err := os.OpenFile(tmp, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o755)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, resp.Body); err != nil {
		out.Close()
		return err
	}
	if err := out.Close(); err != nil {
		return err
	}
	return os.Rename(tmp, dest)
}

var versionRe = regexp.MustCompile(`\d+\.\d+(\.\d+)?`)

// Version is the installed Terminus's version.
func Version(root string) (string, error) {
	out, err := Output(root, "--version")
	if err != nil {
		return "", err
	}
	if v := versionRe.FindString(out); v != "" {
		return v, nil
	}
	return strings.TrimSpace(out), nil
}

// Status is Terminus's state for the app.
type Status struct {
	Installed bool     `json:"installed"`
	Version   string   `json:"version,omitempty"`
	PHP       string   `json:"php,omitempty"`
	LoggedIn  bool     `json:"logged_in"`
	Email     string   `json:"email,omitempty"`
	SSHKey    string   `json:"ssh_key,omitempty"` // the local public key's file
	KeyAdded  bool     `json:"key_added"`         // SiteMan added it to Pantheon
	Missing   []string `json:"missing,omitempty"` // tools or PHP extensions to install
	Error     string   `json:"error,omitempty"`
}

// GetStatus checks Terminus, its login and the SSH key.
func GetStatus(root string) Status {
	st := Status{Installed: Installed(root)}
	bin, v, err := PHP()
	if err != nil {
		st.Error = err.Error()
	} else {
		st.PHP = v
		for _, e := range MissingExtensions(bin) {
			st.Missing = append(st.Missing, "php"+v+"-"+e)
		}
	}
	for _, tool := range []string{"rsync", "ssh"} {
		if _, err := exec.LookPath(tool); err != nil {
			st.Missing = append(st.Missing, tool)
		}
	}
	if pub, err := PublicKey(); err == nil {
		st.SSHKey = pub
		st.KeyAdded = keyMarked(root, pub)
	}
	if !st.Installed || st.Error != "" {
		return st
	}
	if st.Version, err = Version(root); err != nil {
		st.Error = err.Error()
		return st
	}
	email, err := WhoAmI(root)
	if err != nil {
		st.Error = err.Error()
		return st
	}
	st.Email, st.LoggedIn = email, email != ""
	return st
}

// WhoAmI is the logged-in account's email, "" when logged out.
func WhoAmI(root string) (string, error) {
	out, err := Output(root, "auth:whoami")
	if err != nil {
		if strings.Contains(strings.ToLower(err.Error()), "not logged in") {
			return "", nil
		}
		return "", err
	}
	out = strings.TrimSpace(out)
	if strings.Contains(strings.ToLower(out), "not logged in") || !strings.Contains(out, "@") {
		return "", nil
	}
	return out, nil
}

var tokenRe = regexp.MustCompile(`^[A-Za-z0-9_-]{20,200}$`)

// Login saves a machine token with Terminus.
func Login(root, token string) (string, error) {
	token = strings.TrimSpace(token)
	if !tokenRe.MatchString(token) {
		return "", errors.New("that doesn't look like a machine token; copy it from Pantheon's dashboard (Personal Settings, Machine Tokens)")
	}
	if _, err := Output(root, "auth:login", "--machine-token="+token); err != nil {
		return "", err
	}
	return WhoAmI(root)
}

// Logout forgets Terminus's saved tokens.
func Logout(root string) error {
	_, err := Output(root, "auth:logout")
	return err
}

// Site is one Pantheon site the account can reach.
type Site struct {
	Name      string `json:"name"`
	ID        string `json:"id"`
	Framework string `json:"framework,omitempty"`
}

// Sites lists the account's sites, by name.
func Sites(root string) ([]Site, error) {
	out, err := Output(root, "site:list", "--format=json", "--fields=name,id,framework")
	if err != nil {
		return nil, err
	}
	rows, err := jsonRows(out)
	if err != nil {
		return nil, err
	}
	var sites []Site
	for _, r := range rows {
		sites = append(sites, Site{Name: r["name"], ID: r["id"], Framework: r["framework"]})
	}
	sort.Slice(sites, func(i, j int) bool { return sites[i].Name < sites[j].Name })
	return sites, nil
}

// Envs lists a site's environments: dev, test, live, then the multidevs.
func Envs(root, site string) ([]string, error) {
	if !ValidName(site) {
		return nil, fmt.Errorf("invalid Pantheon site %q", site)
	}
	out, err := Output(root, "env:list", site, "--format=json", "--fields=id")
	if err != nil {
		return nil, err
	}
	rows, err := jsonRows(out)
	if err != nil {
		return nil, err
	}
	rank := map[string]int{"dev": 0, "test": 1, "live": 2}
	var envs []string
	for _, r := range rows {
		if r["id"] != "" {
			envs = append(envs, r["id"])
		}
	}
	sort.Slice(envs, func(i, j int) bool {
		ri, iok := rank[envs[i]]
		rj, jok := rank[envs[j]]
		switch {
		case iok && jok:
			return ri < rj
		case iok != jok:
			return iok
		}
		return envs[i] < envs[j]
	})
	return envs, nil
}

// jsonRows reads Terminus's JSON tables, which come as an object keyed by
// row id or as a list.
func jsonRows(out string) ([]map[string]string, error) {
	out = strings.TrimSpace(out)
	if out == "" || out == "[]" || out == "{}" {
		return nil, nil
	}
	conv := func(m map[string]any) map[string]string {
		r := map[string]string{}
		for k, v := range m {
			if v != nil {
				r[k] = fmt.Sprint(v)
			}
		}
		return r
	}
	var list []map[string]any
	if json.Unmarshal([]byte(out), &list) == nil {
		var rows []map[string]string
		for _, m := range list {
			rows = append(rows, conv(m))
		}
		return rows, nil
	}
	var obj map[string]map[string]any
	if err := json.Unmarshal([]byte(out), &obj); err != nil {
		return nil, fmt.Errorf("unexpected Terminus output: %s", shorten(out))
	}
	keys := make([]string, 0, len(obj))
	for k := range obj {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	var rows []map[string]string
	for _, k := range keys {
		r := conv(obj[k])
		if r["id"] == "" {
			r["id"] = k
		}
		rows = append(rows, r)
	}
	return rows, nil
}

func shorten(s string) string {
	if len(s) > 200 {
		return s[:200] + "..."
	}
	return s
}

var nameRe = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,62}$`)

// ValidName checks a Pantheon site or environment name.
func ValidName(s string) bool { return nameRe.MatchString(s) }
