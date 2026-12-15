// Package gitclone clones a site's repository into the sites folder, as the
// user, over SSH or HTTPS. Git never prompts: SSH runs in batch mode (and
// accepts a host key the first time), HTTPS uses only saved credentials (Git
// Credential Manager from Git for Windows works). A failure says what to do.
package gitclone

import (
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
)

// Repo is a repository address split into its parts.
type Repo struct {
	User string // "git" for SSH; "" or the account name for HTTPS
	Host string // bitbucket.org
	Path string // owner/repo (no .git)
}

var scpLike = regexp.MustCompile(`^([A-Za-z0-9._-]+)@([A-Za-z0-9.-]+):([A-Za-z0-9._~/-]+)$`)
var safePath = regexp.MustCompile(`^[A-Za-z0-9._~-]+(/[A-Za-z0-9._~-]+)+$`)
var safeHost = regexp.MustCompile(`^[A-Za-z0-9]([A-Za-z0-9.-]*[A-Za-z0-9])?(:[0-9]+)?$`)

// Parse reads git@host:owner/repo.git, ssh://git@host/owner/repo and
// https://[user@]host/owner/repo[.git].
func Parse(s string) (Repo, error) {
	s = strings.TrimSpace(s)
	// "git clone <url>" pasted whole.
	s = strings.TrimSpace(strings.TrimPrefix(s, "git clone "))
	var r Repo
	if m := scpLike.FindStringSubmatch(s); m != nil {
		r = Repo{User: m[1], Host: m[2], Path: m[3]}
	} else {
		u, err := url.Parse(s)
		if err != nil || (u.Scheme != "https" && u.Scheme != "http" && u.Scheme != "ssh") || u.Host == "" {
			return Repo{}, fmt.Errorf("%q isn't a repository address (git@host:team/repo.git or https://host/team/repo.git)", s)
		}
		r = Repo{Host: u.Host, Path: strings.TrimPrefix(u.Path, "/")}
		if u.User != nil {
			r.User = u.User.Username()
		}
		if u.Scheme == "ssh" && r.User == "" {
			r.User = "git"
		}
		if u.Scheme != "ssh" && r.User == "git" {
			r.User = ""
		}
	}
	r.Path = strings.TrimSuffix(strings.TrimSuffix(r.Path, "/"), ".git")
	if !safeHost.MatchString(r.Host) || !safePath.MatchString(r.Path) || strings.HasPrefix(r.Path, "-") ||
		(r.User != "" && !regexp.MustCompile(`^[A-Za-z0-9._-]+$`).MatchString(r.User)) {
		return Repo{}, fmt.Errorf("%q isn't a repository address ForgeSites can use", s)
	}
	return r, nil
}

// SSH is the address for SSH: git@host:owner/repo.git.
func (r Repo) SSH() string {
	host := r.Host
	if h, _, ok := strings.Cut(host, ":"); ok {
		host = h // an HTTPS port means nothing to SSH
	}
	return "git@" + host + ":" + r.Path + ".git"
}

// HTTPS is the address for HTTPS, keeping an account name that was given.
func (r Repo) HTTPS() string {
	user := ""
	if r.User != "" && r.User != "git" {
		user = r.User + "@"
	}
	return "https://" + user + r.Host + "/" + r.Path + ".git"
}

// Name is the repository's own name, the default folder.
func (r Repo) Name() string { return filepath.Base(r.Path) }

// Clone clones address into dest. It refuses a dest that holds anything.
func Clone(address, dest string, out io.Writer) error {
	if ents, err := os.ReadDir(dest); err == nil && len(ents) > 0 {
		return fmt.Errorf("%s already exists and isn't empty; pick another folder name", dest)
	}
	if err := os.MkdirAll(filepath.Dir(dest), 0o755); err != nil {
		return fmt.Errorf("can't create %s: %w", filepath.Dir(dest), err)
	}
	cmd := exec.Command("git", "clone", "--progress", "--", address, dest)
	cmd.Env = append(os.Environ(),
		"GIT_TERMINAL_PROMPT=0",
		"GIT_SSH_COMMAND=ssh -o BatchMode=yes -o StrictHostKeyChecking=accept-new",
	)
	var log strings.Builder
	cmd.Stdout = io.MultiWriter(out, &log)
	cmd.Stderr = io.MultiWriter(out, &log)
	if err := cmd.Run(); err != nil {
		_ = os.RemoveAll(dest) // git leaves a half-made folder on some failures
		return errors.New(Hint(address, log.String()))
	}
	return nil
}

// Hint turns git's failure into what to do about it.
func Hint(address, output string) string {
	ssh := !strings.HasPrefix(address, "https://") && !strings.HasPrefix(address, "http://")
	switch {
	case ssh && strings.Contains(output, "Permission denied (publickey"):
		return "the Git host refused your SSH key. Add your SSH key to your account there (Bitbucket: Personal settings > SSH keys; the Copy My SSH Key button gives it to you), or clone over HTTPS"
	case !ssh && (strings.Contains(output, "could not read Username") || strings.Contains(output, "Authentication failed") || strings.Contains(output, "terminal prompts disabled")):
		return "HTTPS needs a saved login (Git Credential Manager from Git for Windows, or a token), and there is none for this host. Clone over SSH instead, or sign in once with Git Credential Manager"
	case strings.Contains(output, "not found") || strings.Contains(output, "does not exist") || strings.Contains(output, "not appear to be a git repository"):
		return "the repository wasn't found: check the address, and that your account can see it"
	case strings.Contains(output, "Could not resolve host"):
		return "the Git host can't be reached: check the address and your internet connection"
	}
	lines := strings.Split(strings.TrimSpace(output), "\n")
	return "git clone failed: " + lines[len(lines)-1]
}

// PublicKey returns the user's SSH public key (ed25519, then ecdsa, then
// rsa), creating ~/.ssh/id_ed25519 when there is none and create is set.
func PublicKey(create bool) (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	for _, n := range []string{"id_ed25519", "id_ecdsa", "id_rsa"} {
		if b, err := os.ReadFile(filepath.Join(home, ".ssh", n+".pub")); err == nil {
			return strings.TrimSpace(string(b)), nil
		}
	}
	if !create {
		return "", errors.New("no SSH key yet")
	}
	key := filepath.Join(home, ".ssh", "id_ed25519")
	if err := os.MkdirAll(filepath.Dir(key), 0o700); err != nil {
		return "", err
	}
	host, _ := os.Hostname()
	if out, err := exec.Command("ssh-keygen", "-q", "-t", "ed25519", "-N", "", "-C", "forgesites@"+host, "-f", key).CombinedOutput(); err != nil {
		return "", fmt.Errorf("ssh-keygen: %v: %s", err, strings.TrimSpace(string(out)))
	}
	b, err := os.ReadFile(key + ".pub")
	return strings.TrimSpace(string(b)), err
}
