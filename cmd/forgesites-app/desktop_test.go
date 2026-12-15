package main

import (
	"os"
	"path/filepath"
	"forgesites/internal/api"
	"strings"
	"testing"
)

func TestDesktopConfig(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	if found, _ := desktopState(); found {
		t.Fatal("found Claude Desktop in an empty home")
	}
	dir := filepath.Join(home, ".config", "Claude")
	os.MkdirAll(dir, 0o755)
	f := filepath.Join(dir, "claude_desktop_config.json")
	os.WriteFile(f, []byte(`{"mcpServers":{"other":{"command":"x"}},"globalShortcut":"Ctrl+Space"}`), 0o644)
	if err := setDesktop(true); err != nil {
		t.Fatal(err)
	}
	if found, on := desktopState(); !found || !on {
		t.Fatal("not connected")
	}
	data, _ := os.ReadFile(f)
	for _, want := range []string{`"other"`, `"globalShortcut"`, `"forgesites"`, `"mcp"`} {
		if !strings.Contains(string(data), want) {
			t.Fatalf("missing %s in\n%s", want, data)
		}
	}
	if err := setDesktop(false); err != nil {
		t.Fatal(err)
	}
	data, _ = os.ReadFile(f)
	if strings.Contains(string(data), "forgesites") || !strings.Contains(string(data), "other") {
		t.Fatalf("after disconnect:\n%s", data)
	}
	os.WriteFile(f, []byte(`{broken`), 0o644)
	if err := setDesktop(true); err == nil {
		t.Fatal("overwrote a broken file")
	}
}

func TestBranchItems(t *testing.T) {
	b := &api.GitBranches{Current: "develop", Local: []string{"develop", "main"}, Remote: []string{"origin/develop", "origin/release"}}
	sw := branchItems(b, "", false)
	if len(sw) != 3 || sw[0].note != "current" || sw[2].name != "origin/release" {
		t.Fatalf("%+v", sw)
	}
	if all := branchItems(b, "", true); len(all) != 4 {
		t.Fatalf("%+v", all)
	}
	if f := branchItems(b, "REL", false); len(f) != 1 || f[0].name != "origin/release" {
		t.Fatalf("%+v", f)
	}
}
