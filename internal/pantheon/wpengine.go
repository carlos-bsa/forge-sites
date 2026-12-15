package pantheon

// WP Engine: pull only. Each WP Engine install is reached through its SSH
// gateway, <install>@<install>.ssh.wpengine.net, with an SSH key added to a
// WP Engine account. People with installs on more than one account have one
// key per account; linking an install tries every key and remembers the one
// that gets in. The database comes from `wp db export` on the gateway,
// streamed into the site (after a snapshot, like an import), and the files
// with rsync. Nothing is ever sent to WP Engine.

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"
)

var installRe = regexp.MustCompile(`^[a-z][a-z0-9]{2,31}$`)

// ValidInstall reports whether name looks like a WP Engine install name.
func ValidInstall(name string) bool { return installRe.MatchString(name) }

// GatewayHost is overridable in tests.
var GatewayHost = func(install string) string { return install + ".ssh.wpengine.net" }

func wpeFile(root string) string { return filepath.Join(root, "wpengine.json") }

// WPEInstall is what ForgeSites remembers about an install.
type WPEInstall struct {
	Key  string `json:"key"`            // private key that gets in
	Home string `json:"home,omitempty"` // its WordPress address when linked
}

func loadWPE(root string) map[string]WPEInstall {
	m := map[string]WPEInstall{}
	if b, err := os.ReadFile(wpeFile(root)); err == nil {
		var f struct {
			Installs map[string]WPEInstall `json:"installs"`
		}
		if json.Unmarshal(b, &f) == nil && f.Installs != nil {
			m = f.Installs
		}
	}
	return m
}

func saveWPE(root string, m map[string]WPEInstall) error {
	b, _ := json.MarshalIndent(map[string]any{"installs": m}, "", "  ")
	if err := os.MkdirAll(root, 0o700); err != nil {
		return err
	}
	return os.WriteFile(wpeFile(root), append(b, '\n'), 0o600)
}

// WPEInstallInfo is a linked install's saved details.
func WPEInstallInfo(root, install string) (WPEInstall, bool) {
	i, ok := loadWPE(root)[install]
	return i, ok
}

// SSHKeys lists the user's private keys: every ~/.ssh file with a .pub
// next to it, plus ForgeSites' Pantheon keys.
func SSHKeys() []string {
	home, _ := os.UserHomeDir()
	seen := map[string]bool{}
	var out []string
	pubs, _ := filepath.Glob(filepath.Join(home, ".ssh", "*.pub"))
	for _, pub := range pubs {
		key := strings.TrimSuffix(pub, ".pub")
		if st, err := os.Stat(key); err == nil && st.Mode().IsRegular() && !seen[key] {
			seen[key] = true
			out = append(out, key)
		}
	}
	sort.Strings(out)
	return out
}

// wpeSSH is the ssh command line for an install with a key.
func wpeSSH(key string) []string {
	return []string{"-i", key, "-o", "IdentitiesOnly=yes", "-o", "BatchMode=yes",
		"-o", "StrictHostKeyChecking=accept-new", "-o", "ConnectTimeout=20", "-o", "ServerAliveInterval=30"}
}

// wpeRemote runs in the install's folder on the gateway.
func wpeRemote(install, command string) string {
	return "cd /sites/" + install + " 2>/dev/null || cd ~/sites/" + install + " 2>/dev/null; " + command
}

func wpeTarget(install string) string { return install + "@" + GatewayHost(install) }

// sshBin is swapped in tests.
var sshBin = "ssh"

// LinkWPE finds the key that gets into install and remembers it. It returns
// the install's WordPress address.
func LinkWPE(root, install string) (WPEInstall, error) {
	if !ValidInstall(install) {
		return WPEInstall{}, fmt.Errorf("%q isn't a WP Engine install name (lowercase letters and digits, as in the User Portal)", install)
	}
	keys := SSHKeys()
	if saved, ok := loadWPE(root)[install]; ok && fileExists(saved.Key) {
		keys = append([]string{saved.Key}, keys...) // try the known one first
	}
	if len(keys) == 0 {
		return WPEInstall{}, errors.New("you have no SSH key in WSL yet: create one with Copy My SSH Key (Add Site > Clone) or on the WP Engine tab, and add it in WP Engine's User Portal (Profile > SSH keys)")
	}
	type result struct {
		key, home, out string
		err            error
	}
	results := make([]result, len(keys))
	var wg sync.WaitGroup
	for i, key := range keys {
		wg.Add(1)
		go func(i int, key string) {
			defer wg.Done()
			ctx, cancel := context.WithTimeout(context.Background(), 40*time.Second)
			defer cancel()
			args := append(wpeSSH(key), wpeTarget(install), wpeRemote(install, "wp option get home --skip-plugins --skip-themes"))
			out, err := exec.CommandContext(ctx, sshBin, args...).CombinedOutput()
			results[i] = result{key: key, out: string(out), err: err}
			if err == nil {
				results[i].home = lastLine(string(out))
			}
		}(i, key)
	}
	wg.Wait()
	for _, r := range results {
		if r.err == nil && strings.Contains(r.home, "://") {
			info := WPEInstall{Key: r.key, Home: r.home}
			m := loadWPE(root)
			m[install] = info
			return info, saveWPE(root, m)
		}
	}
	// Say why: no key got in, or the install isn't there.
	for _, r := range results {
		switch {
		case strings.Contains(r.out, "Could not resolve hostname"):
			return WPEInstall{}, fmt.Errorf("there's no WP Engine install called %s (its SSH address doesn't exist)", install)
		case r.err == nil:
			return WPEInstall{}, fmt.Errorf("got into %s, but WordPress didn't answer: %s", install, strings.TrimSpace(r.out))
		}
	}
	names := make([]string, len(keys))
	for i, k := range keys {
		names[i] = filepath.Base(k)
	}
	return WPEInstall{}, fmt.Errorf("none of your SSH keys (%s) gets into %s: add the right one in WP Engine's User Portal (Profile > SSH keys); it can take a few minutes to work", strings.Join(names, ", "), install)
}

func lastLine(s string) string {
	lines := strings.Split(strings.TrimSpace(s), "\n")
	return strings.TrimSpace(lines[len(lines)-1])
}

// WPEOptions choose what a WP Engine pull copies.
type WPEOptions struct {
	Install string
	DB      bool
	Uploads bool
	Code    bool // plugins and themes too
}

// PullWPE copies an install's database and/or files into the local site.
func PullWPE(w io.Writer, root string, l Local, o WPEOptions) error {
	if !ValidInstall(o.Install) {
		return fmt.Errorf("invalid install %q", o.Install)
	}
	if !o.DB && !o.Uploads && !o.Code {
		return errors.New("choose the database, the uploads, or plugins and themes")
	}
	info, ok := loadWPE(root)[o.Install]
	if !ok || !fileExists(info.Key) {
		fmt.Fprintf(w, "== Finding the SSH key for %s\n", o.Install)
		var err error
		if info, err = LinkWPE(root, o.Install); err != nil {
			return err
		}
	}
	fmt.Fprintf(w, "Using the key %s\n", filepath.Base(info.Key))
	if o.DB {
		fmt.Fprintf(w, "\n== Database: %s -> %s\n", o.Install, l.DB)
		if err := Import(w, root, l, Source{WPEngine: o.Install, Key: info.Key}); err != nil {
			return err
		}
	}
	var dirs []string
	if o.Uploads {
		dirs = append(dirs, "uploads")
	}
	if o.Code {
		dirs = append(dirs, "plugins", "themes", "mu-plugins")
	}
	for _, d := range dirs {
		dest := filepath.Join(l.Dir, "wp-content", d)
		if err := os.MkdirAll(dest, 0o755); err != nil {
			return err
		}
		fmt.Fprintf(w, "\n== Files: %s wp-content/%s -> %s\n", o.Install, d, dest)
		ssh := sshBin + " " + strings.Join(quoteAll(wpeSSH(info.Key)), " ")
		src := wpeTarget(o.Install) + ":/sites/" + o.Install + "/wp-content/" + d + "/"
		cmd := exec.Command("rsync", "-rlz", "--size-only", "--human-readable", "--info=stats1,progress2",
			"--exclude=.DS_Store", "--exclude=cache/", "-e", ssh, src, dest+"/")
		ShowCmd(w, "rsync", cmd.Args[1:]...)
		cmd.Stdout, cmd.Stderr = w, w
		if err := cmd.Run(); err != nil {
			if d == "mu-plugins" {
				fmt.Fprintln(w, "(no mu-plugins there)")
				continue
			}
			return fmt.Errorf("rsync %s: %v", d, err)
		}
	}
	fmt.Fprintf(w, "\nPulled %s into %s.\n", o.Install, l.Name)
	return nil
}

func quoteAll(args []string) []string {
	out := make([]string, len(args))
	for i, a := range args {
		if strings.ContainsAny(a, " '\"") {
			a = "'" + strings.ReplaceAll(a, "'", `'\''`) + "'"
		}
		out[i] = a
	}
	return out
}

// wpeDump starts `wp db export` on the gateway.
func wpeDump(install, key string) (io.ReadCloser, string, func() error, error) {
	remote := wpeRemote(install, "wp db export - --skip-plugins --skip-themes --single-transaction --quick")
	args := append(append(wpeSSH(key), "-C"), wpeTarget(install), remote)
	cmd := exec.Command(sshBin, args...)
	r, wait, err := startDump(cmd)
	if err != nil {
		return nil, "", nil, err
	}
	return readCloser{bufio.NewReaderSize(r, 1<<16), r}, "ssh " + wpeTarget(install) + " wp db export -", wait, nil
}

// wpeHosts are an install's own WP Engine addresses, moved to .test too.
func wpeHosts(install string) []string {
	return []string{install + ".wpengine.com", install + ".wpenginepowered.com"}
}
