package pantheon

import (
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
)

// Accounts ("profiles"): Terminus keeps one machine token per email in
// ~/.terminus/cache/tokens and one logged-in session. ForgeSites lists every
// saved token as an account, switches between them with
// `terminus auth:login --email=`, and gives each its own SSH key (a
// Pantheon account and its key go together). Its choices live in
// <root>/terminus/accounts.json.

// Account is one Pantheon login ForgeSites knows.
type Account struct {
	Email    string `json:"email"`
	Active   bool   `json:"active"`              // Terminus is logged in as it
	SSHKey   string `json:"ssh_key,omitempty"`   // its public key file
	KeyAdded bool   `json:"key_added,omitempty"` // ForgeSites added that key to this account
	OwnKey   bool   `json:"own_key,omitempty"`   // picked for this account (not the default key)
}

type accountsFile struct {
	Active string            `json:"active,omitempty"` // last email Terminus was seen logged in as
	Keys   map[string]string `json:"keys,omitempty"`   // email -> public key file
	Added  map[string]string `json:"added,omitempty"`  // email -> sum of the key added to it
	Sites  map[string]string `json:"sites,omitempty"`  // Pantheon site -> the email that reached it
}

func accountsPath(root string) string { return filepath.Join(root, "terminus", "accounts.json") }

func readAccounts(root string) accountsFile {
	var a accountsFile
	if data, err := os.ReadFile(accountsPath(root)); err == nil {
		_ = json.Unmarshal(data, &a)
	}
	if a.Keys == nil {
		a.Keys = map[string]string{}
	}
	if a.Added == nil {
		a.Added = map[string]string{}
	}
	if a.Sites == nil {
		a.Sites = map[string]string{}
	}
	return a
}

func writeAccounts(root string, a accountsFile) error {
	if err := os.MkdirAll(filepath.Dir(accountsPath(root)), 0o700); err != nil {
		return err
	}
	data, _ := json.MarshalIndent(a, "", "  ")
	return os.WriteFile(accountsPath(root), data, 0o600)
}

func updateAccounts(root string, fn func(*accountsFile)) {
	a := readAccounts(root)
	fn(&a)
	_ = writeAccounts(root, a)
}

// noteActive remembers who Terminus is logged in as (WhoAmI calls it), so
// commands can pick that account's SSH key without asking Terminus again.
func noteActive(root, email string) {
	if readAccounts(root).Active != email {
		updateAccounts(root, func(a *accountsFile) { a.Active = email })
	}
}

// Accounts lists the saved logins, the active one marked, with their keys.
func Accounts(root, active string) []Account {
	emails := SavedLogins()
	if active != "" && !contains(emails, active) {
		emails = append(emails, active)
		sort.Strings(emails)
	}
	var out []Account
	for _, e := range emails {
		pub := KeyFor(root, e)
		a := readAccounts(root)
		out = append(out, Account{Email: e, Active: e == active, SSHKey: pub,
			KeyAdded: pub != "" && keyAddedTo(root, e, pub), OwnKey: a.Keys[e] != ""})
	}
	return out
}

func contains(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}

// KeyFor is the public key file an account uses: the one picked for it,
// else the default key (~/.ssh/id_ed25519.pub, id_rsa.pub...). "" = none yet.
func KeyFor(root, email string) string {
	if k := readAccounts(root).Keys[email]; k != "" {
		if _, err := os.Stat(k); err == nil {
			return k
		}
	}
	if pub, err := PublicKey(); err == nil {
		return pub
	}
	return ""
}

func keyAddedTo(root, email, pub string) bool {
	sum := keySum(pub)
	if sum == "" {
		return false
	}
	if readAccounts(root).Added[email] == sum {
		return true
	}
	// Before accounts (0.14), one marker said the default key was added.
	def, _ := PublicKey()
	return pub == def && keyMarked(root, pub) && len(SavedLogins()) <= 1
}

// activeKey is the private key file for the account Terminus is logged in
// as, "" when it's the default key (ssh finds that one by itself).
func activeKey(root string) string {
	a := readAccounts(root)
	if a.Active == "" || a.Keys[a.Active] == "" {
		return ""
	}
	priv := strings.TrimSuffix(KeyFor(root, a.Active), ".pub")
	if _, err := os.Stat(priv); err != nil {
		return ""
	}
	return priv
}

// sshEnv makes ssh (Terminus's remote commands) use the active account's
// key: a wrapper named ssh, first on PATH, adds -i <key>.
func sshEnv(root string) []string {
	priv := activeKey(root)
	if priv == "" {
		return nil
	}
	real, err := exec.LookPath("ssh")
	if err != nil {
		return nil
	}
	dir := filepath.Join(root, "terminus", "sshbin")
	script := "#!/bin/sh\nexec " + shellQuote(real) + " -i \"$FORGESITES_SSH_KEY\" -o IdentitiesOnly=yes \"$@\"\n"
	wrapper := filepath.Join(dir, "ssh")
	if old, err := os.ReadFile(wrapper); err != nil || string(old) != script {
		if os.MkdirAll(dir, 0o700) != nil || os.WriteFile(wrapper, []byte(script), 0o700) != nil {
			return nil
		}
	}
	return []string{"PATH=" + dir + string(os.PathListSeparator) + os.Getenv("PATH"), "FORGESITES_SSH_KEY=" + priv}
}

// sshOpts are rsync's extra ssh options for the active account's key.
func sshOpts(root string) string {
	if priv := activeKey(root); priv != "" {
		return " -i " + shellQuote(priv) + " -o IdentitiesOnly=yes"
	}
	return ""
}

func shellQuote(s string) string { return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'" }

// PublicKeys lists the public key files in ~/.ssh.
func PublicKeys() []string {
	home, err := os.UserHomeDir()
	if err != nil {
		return nil
	}
	files, _ := filepath.Glob(filepath.Join(home, ".ssh", "*.pub"))
	var out []string
	for _, f := range files {
		if _, err := os.Stat(strings.TrimSuffix(f, ".pub")); err == nil {
			out = append(out, f) // only keys whose private half is here
		}
	}
	sort.Strings(out)
	return out
}

var slugRe = regexp.MustCompile(`[^a-z0-9]+`)

// UseKey picks an account's SSH key: an existing public key file, or a new
// one ("new") made as ~/.ssh/id_ed25519_pantheon_<email>.
func UseKey(w io.Writer, root, email, pub string) (string, error) {
	if !emailRe.MatchString(email) {
		return "", fmt.Errorf("invalid email %q", email)
	}
	if pub == "new" {
		home, _ := os.UserHomeDir()
		slug := strings.Trim(slugRe.ReplaceAllString(strings.ToLower(email), "_"), "_")
		key := filepath.Join(home, ".ssh", "id_ed25519_pantheon_"+slug)
		if err := os.MkdirAll(filepath.Dir(key), 0o700); err != nil {
			return "", err
		}
		if _, err := os.Stat(key); err != nil {
			fmt.Fprintln(w, "Creating an SSH key for", email+":", key+".pub")
			out, err := exec.Command("ssh-keygen", "-q", "-t", "ed25519", "-N", "", "-C", email+" (ForgeSites)", "-f", key).CombinedOutput()
			if err != nil {
				return "", fmt.Errorf("ssh-keygen: %v: %s", err, strings.TrimSpace(string(out)))
			}
		}
		pub = key + ".pub"
	}
	if !strings.HasSuffix(pub, ".pub") {
		return "", errors.New("pick a .pub file")
	}
	if _, err := os.Stat(strings.TrimSuffix(pub, ".pub")); err != nil {
		return "", fmt.Errorf("%s has no private key next to it", pub)
	}
	updateAccounts(root, func(a *accountsFile) { a.Keys[email] = pub })
	return pub, nil
}

// Switch makes Terminus use another saved account.
func Switch(root, email string) (string, error) {
	return LoginSaved(root, email)
}

// Forget logs one account out: Terminus's saved token for it goes, and if it
// was the active one, the session too (then another saved account, if any,
// takes over). `terminus auth:logout` would forget every account.
func Forget(root, email string) error {
	if !emailRe.MatchString(email) {
		return fmt.Errorf("invalid email %q", email)
	}
	if err := os.Remove(filepath.Join(TokensDir(), email)); err != nil && !os.IsNotExist(err) {
		return err
	}
	cur, _ := WhoAmI(root)
	if cur == email || cur == "" {
		_ = os.Remove(sessionFile())
		for _, other := range SavedLogins() {
			if e, err := LoginSaved(root, other); err == nil && e != "" {
				break
			}
		}
		if e, _ := WhoAmI(root); e == email {
			return errors.New("Terminus still has the session for " + email + "; use Log Out of All")
		}
	}
	updateAccounts(root, func(a *accountsFile) {
		delete(a.Added, email)
		if a.Active == email {
			a.Active = ""
		}
	})
	return nil
}

// sessionFile is Terminus's logged-in session.
func sessionFile() string {
	if d := os.Getenv("TERMINUS_CACHE_DIR"); d != "" {
		return filepath.Join(d, "session")
	}
	home, _ := os.UserHomeDir()
	return filepath.Join(home, ".terminus", "cache", "session")
}

// rememberSite notes which account reached a Pantheon site, so a later pull
// or push switches to it by itself.
func rememberSite(root, site, email string) {
	if site == "" || email == "" || readAccounts(root).Sites[site] == email {
		return
	}
	updateAccounts(root, func(a *accountsFile) { a.Sites[site] = email })
}

// LinkedWithActive notes that a site was linked while Terminus used the
// active account (from the app's site list), which is the one it belongs to.
func LinkedWithActive(root, site string) {
	if a := readAccounts(root); a.Active != "" {
		rememberSite(root, site, a.Active)
	}
}

// AccountFor is the account that last reached a Pantheon site ("" = unknown).
func AccountFor(root, site string) string { return readAccounts(root).Sites[site] }

// useAccountFor switches Terminus to the account a site was used with, when
// that's another saved account. It says so in the job's output.
func useAccountFor(w io.Writer, root, site string) {
	want := AccountFor(root, site)
	if want == "" {
		return
	}
	cur, err := WhoAmI(root)
	if err != nil || cur == want || !contains(SavedLogins(), want) {
		return
	}
	fmt.Fprintf(w, "%s was used with Pantheon account %s; switching to it (was %s).\n", site, want, cur)
	if _, err := LoginSaved(root, want); err != nil {
		fmt.Fprintln(w, "Couldn't switch:", err)
	}
}
