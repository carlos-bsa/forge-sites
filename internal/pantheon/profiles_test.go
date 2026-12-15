package pantheon

import (
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// fakeAccounts is a Terminus stand-in with real accounts: the session file
// holds the logged-in email, tokens are files named by email.
const fakeAccounts = `<?php
$a = array_slice($argv, 1);
file_put_contents(getenv('FAKE_LOG'), implode(' ', $a) . "\n", FILE_APPEND);
$session = getenv('TERMINUS_CACHE_DIR') . '/session';
$tokens = getenv('TERMINUS_TOKENS_DIR');
switch ($a[0] ?? '') {
case '--version': echo "Terminus 4.1.2\n"; break;
case 'auth:whoami':
  if (file_exists($session)) { echo file_get_contents($session) . "\n"; } else { fwrite(STDERR, " [notice] You are not logged in.\n"); }
  break;
case 'auth:login':
  foreach ($a as $x) {
    if (strpos($x, '--email=') === 0) { $e = substr($x, 8); if (!file_exists("$tokens/$e")) { fwrite(STDERR, "[error] no token\n"); exit(1); } file_put_contents($session, $e); }
    if (strpos($x, '--machine-token=') === 0) { $e = substr($x, 16, 5) . '@example.com'; file_put_contents("$tokens/$e", '{}'); file_put_contents($session, $e); }
  }
  break;
case 'auth:logout': @unlink($session); foreach (glob("$tokens/*") as $f) unlink($f); break;
case 'ssh-key:add': echo "Added\n"; break;
case 'site:list': echo json_encode(['u1' => ['name' => 'site-' . substr(file_get_contents($session), 0, 5), 'id' => 'u1', 'framework' => 'wordpress']]); break;
default: fwrite(STDERR, "[error] not defined\n"); exit(1);
}
`

func TestAccounts(t *testing.T) {
	if _, err := exec.LookPath("ssh-keygen"); err != nil {
		t.Skip("no ssh-keygen")
	}
	root, log := setup(t)
	os.WriteFile(Phar(root), []byte(fakeAccounts), 0o644)
	cache, tokens, home := t.TempDir(), t.TempDir(), t.TempDir()
	t.Setenv("TERMINUS_CACHE_DIR", cache)
	t.Setenv("TERMINUS_TOKENS_DIR", tokens)
	t.Setenv("HOME", home)

	// Two accounts, logged in one after the other.
	if e, err := Login(root, "aaaaa"+strings.Repeat("x", 30)); err != nil || e != "aaaaa@example.com" {
		t.Fatalf("login a: %q %v", e, err)
	}
	if _, err := Sites(root); err != nil {
		t.Fatal(err)
	}
	if e, err := Login(root, "bbbbb"+strings.Repeat("x", 30)); err != nil || e != "bbbbb@example.com" {
		t.Fatalf("login b: %q %v", e, err)
	}
	Sites(root)
	st := GetStatus(root)
	if len(st.Accounts) != 2 || !st.Accounts[1].Active || st.Accounts[0].Active || st.Email != "bbbbb@example.com" {
		t.Fatalf("accounts = %+v", st.Accounts)
	}
	if AccountFor(root, "site-aaaaa") != "aaaaa@example.com" || AccountFor(root, "site-bbbbb") != "bbbbb@example.com" {
		t.Fatalf("site accounts: %+v", readAccounts(root).Sites)
	}

	// Each account its own key; b's key is used by ssh.
	pubA, err := UseKey(io.Discard, root, "aaaaa@example.com", "new")
	if err != nil {
		t.Fatal(err)
	}
	pubB, err := UseKey(io.Discard, root, "bbbbb@example.com", "new")
	if err != nil || pubA == pubB {
		t.Fatalf("keys %s %s %v", pubA, pubB, err)
	}
	if got := PublicKeys(); len(got) != 2 {
		t.Fatalf("PublicKeys = %v", got)
	}
	env := strings.Join(sshEnv(root), "\n")
	if !strings.Contains(env, "FORGESITES_SSH_KEY="+strings.TrimSuffix(pubB, ".pub")) {
		t.Fatalf("ssh env = %s", env)
	}
	if o := sshOpts(root); !strings.Contains(o, strings.TrimSuffix(pubB, ".pub")) {
		t.Fatalf("rsync ssh opts = %s", o)
	}
	wrapper, _ := os.ReadFile(filepath.Join(root, "terminus", "sshbin", "ssh"))
	if !strings.Contains(string(wrapper), "-i \"$FORGESITES_SSH_KEY\"") {
		t.Fatalf("wrapper = %s", wrapper)
	}
	// The wrapper really makes ssh use the key (ssh -G prints its settings).
	cmd := exec.Command("ssh", "-G", "appserver.dev.x.drush.in")
	cmd.Env = append(os.Environ(), sshEnv(root)...)
	for _, kv := range sshEnv(root) {
		if strings.HasPrefix(kv, "PATH=") {
			cmd.Path = filepath.Join(strings.Split(strings.TrimPrefix(kv, "PATH="), ":")[0], "ssh")
		}
	}
	out, err := cmd.CombinedOutput()
	if err != nil || !strings.Contains(string(out), "identityfile "+strings.TrimSuffix(pubB, ".pub")) || !strings.Contains(string(out), "identitiesonly yes") {
		t.Fatalf("ssh -G: %v\n%s", err, out)
	}
	if err := EnsureKey(io.Discard, root, false); err != nil {
		t.Fatal(err)
	}
	if st := GetStatus(root); !st.KeyAdded || st.SSHKey != pubB || st.Accounts[0].KeyAdded {
		t.Fatalf("after key: %+v", st)
	}

	// A pull of a's site switches to a.
	useAccountFor(io.Discard, root, "site-aaaaa")
	if e, _ := WhoAmI(root); e != "aaaaa@example.com" {
		t.Fatalf("not switched: %s", e)
	}
	if !strings.Contains(sshOpts(root), strings.TrimSuffix(pubA, ".pub")) {
		t.Fatal("key didn't follow the switch")
	}

	// Log a out: b takes over, b's token stays.
	if err := Forget(root, "aaaaa@example.com"); err != nil {
		t.Fatal(err)
	}
	if e, _ := WhoAmI(root); e != "bbbbb@example.com" {
		t.Fatalf("after forget: %q", e)
	}
	if s := SavedLogins(); len(s) != 1 || s[0] != "bbbbb@example.com" {
		t.Fatalf("saved = %v", s)
	}
	// Log b out too: nobody.
	if err := Forget(root, "bbbbb@example.com"); err != nil {
		t.Fatal(err)
	}
	if e, _ := WhoAmI(root); e != "" {
		t.Fatalf("still logged in as %q", e)
	}
	data, _ := os.ReadFile(log)
	if strings.Contains(string(data), "auth:logout") {
		t.Fatal("Forget used auth:logout (that forgets every account)")
	}
}
