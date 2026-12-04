package main

import (
	"os"
	"path/filepath"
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
	for _, want := range []string{`"other"`, `"globalShortcut"`, `"siteman"`, `"mcp"`} {
		if !strings.Contains(string(data), want) {
			t.Fatalf("missing %s in\n%s", want, data)
		}
	}
	if err := setDesktop(false); err != nil {
		t.Fatal(err)
	}
	data, _ = os.ReadFile(f)
	if strings.Contains(string(data), "siteman") || !strings.Contains(string(data), "other") {
		t.Fatalf("after disconnect:\n%s", data)
	}
	os.WriteFile(f, []byte(`{broken`), 0o644)
	if err := setDesktop(true); err == nil {
		t.Fatal("overwrote a broken file")
	}
}
