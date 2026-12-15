package setup

import (
	"os"
	"path/filepath"
	"testing"
)

func TestWithSystemd(t *testing.T) {
	cases := map[string]string{
		"":                                       "[boot]\nsystemd=true\n",
		"[network]\ngenerateHosts=false\n":       "[network]\ngenerateHosts=false\n\n[boot]\nsystemd=true\n",
		"[boot]\ncommand=x\n":                    "[boot]\nsystemd=true\ncommand=x\n",
		"[boot]\nsystemd = false\n[user]\na=b\n": "[boot]\nsystemd=true\n[user]\na=b\n",
		"[user]\nsystemd=false\n":                "[user]\nsystemd=false\n\n[boot]\nsystemd=true\n",
	}
	for in, want := range cases {
		if got := withSystemd(in); got != want {
			t.Errorf("withSystemd(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestMoveDataLeavesLink(t *testing.T) {
	base := t.TempDir()
	old, new := filepath.Join(base, "siteman"), filepath.Join(base, "forgesites")
	os.Mkdir(old, 0o700)
	os.WriteFile(filepath.Join(old, "config.json"), []byte("{}"), 0o600)
	if err := moveData(old, new, nil); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(new, "config.json")); err != nil {
		t.Fatal("not moved:", err)
	}
	if _, err := os.Stat(filepath.Join(old, "config.json")); err != nil {
		t.Fatal("old path doesn't reach the new folder:", err)
	}
	if err := moveData(old, new, nil); err != nil { // a second run does nothing
		t.Fatal(err)
	}
}
