package pantheon

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// fakeSSH gets in only with the key named "work" and answers wp option get home.
func fakeSSH(t *testing.T) string {
	dir := t.TempDir()
	p := filepath.Join(dir, "ssh")
	script := `#!/bin/sh
key=""
while [ $# -gt 0 ]; do
  case "$1" in
    -i) key="$2"; shift 2;;
    -o) shift 2;;
    -*) shift;;
    *) break;;
  esac
done
target="$1"
case "$target" in
  nosuch@*) echo "ssh: Could not resolve hostname nosuch.ssh.wpengine.net" >&2; exit 255;;
esac
case "$key" in
  */work) ;;
  *) echo "Permission denied (publickey)." >&2; exit 255;;
esac
case "$2" in
  *"wp option get home"*) echo "Warning: something"; echo "https://www.acme.com";;
  *) echo "unexpected: $2" >&2; exit 1;;
esac
`
	if err := os.WriteFile(p, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestLinkWPE(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	ssh := filepath.Join(home, ".ssh")
	os.MkdirAll(ssh, 0o700)
	for _, k := range []string{"personal", "work"} {
		os.WriteFile(filepath.Join(ssh, k), []byte("key"), 0o600)
		os.WriteFile(filepath.Join(ssh, k+".pub"), []byte("ssh-ed25519 AAA"), 0o644)
	}
	os.WriteFile(filepath.Join(ssh, "known_hosts"), nil, 0o600) // no .pub: not a key
	old := sshBin
	sshBin = fakeSSH(t)
	defer func() { sshBin = old }()
	root := t.TempDir()

	if got := SSHKeys(); len(got) != 2 {
		t.Fatalf("keys = %v", got)
	}
	info, err := LinkWPE(root, "acmeprod")
	if err != nil {
		t.Fatal(err)
	}
	if filepath.Base(info.Key) != "work" || info.Home != "https://www.acme.com" {
		t.Fatalf("linked %+v", info)
	}
	if saved, ok := WPEInstallInfo(root, "acmeprod"); !ok || saved != info {
		t.Fatalf("saved %+v %v", saved, ok)
	}
	if _, err := LinkWPE(root, "nosuch"); err == nil || !strings.Contains(err.Error(), "no WP Engine install called nosuch") {
		t.Fatalf("missing install: %v", err)
	}
	if _, err := LinkWPE(root, "Bad-Name"); err == nil {
		t.Fatal("bad name accepted")
	}
	os.Remove(filepath.Join(ssh, "work"))
	if _, err := LinkWPE(root, "otherprod"); err == nil || !strings.Contains(err.Error(), "none of your SSH keys (personal)") {
		t.Fatalf("no key: %v", err)
	}
	if err := PullWPE(os.Stdout, root, Local{}, WPEOptions{Install: "acmeprod"}); err == nil {
		t.Fatal("pull with nothing picked")
	}
}

func TestWPEHelpers(t *testing.T) {
	if got := wpeRemote("acme", "wp x"); !strings.HasPrefix(got, "cd /sites/acme ") || !strings.HasSuffix(got, "; wp x") {
		t.Fatal(got)
	}
	if got := quoteAll([]string{"-i", "/home/a b/key"}); got[1] != "'/home/a b/key'" {
		t.Fatal(got)
	}
	for _, ok := range []string{"acmeprod", "abc", "a1b2"} {
		if !ValidInstall(ok) {
			t.Error(ok)
		}
	}
	for _, bad := range []string{"", "ab", "1abc", "acme-prod", "acme;rm", "-oProxy"} {
		if ValidInstall(bad) {
			t.Error(bad)
		}
	}
}
