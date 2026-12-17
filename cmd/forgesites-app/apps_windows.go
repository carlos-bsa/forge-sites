//go:build windows

package main

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"golang.org/x/sys/windows/registry"
)

// forgeDBInstalled: ForgeDB's setup registers its forgedb:// links.
func forgeDBInstalled() bool {
	k, err := registry.OpenKey(registry.CLASSES_ROOT, `forgedb\shell\open\command`, registry.QUERY_VALUE)
	if err != nil {
		return false
	}
	k.Close()
	return true
}

// openForgeDB opens a forgedb://open?... link. The URL handler keeps the
// query (explorer.exe can drop it).
func openForgeDB(link string) error {
	return exec.Command("rundll32.exe", "url.dll,FileProtocolHandler", link).Start()
}

// forgeGITExe is ForgeGIT's program as its setup recorded it (just for you,
// then for everyone), "" when it isn't installed.
func forgeGITExe() string {
	const key = `Software\Microsoft\Windows\CurrentVersion\Uninstall\ForgeGIT`
	for _, root := range []registry.Key{registry.CURRENT_USER, registry.LOCAL_MACHINE} {
		k, err := registry.OpenKey(root, key, registry.QUERY_VALUE)
		if err != nil {
			continue
		}
		dir, _, err := k.GetStringValue("InstallLocation")
		k.Close()
		dir = strings.Trim(strings.TrimSpace(dir), `"`)
		if err != nil || dir == "" {
			continue
		}
		exe := filepath.Join(dir, "forgegit.exe")
		if _, err := os.Stat(exe); err == nil {
			return exe
		}
	}
	return ""
}

// openForgeGIT opens a folder in ForgeGIT (a running ForgeGIT takes it).
func openForgeGIT(dir string) error {
	exe := forgeGITExe()
	if exe == "" {
		return errors.New("ForgeGIT isn't installed")
	}
	return exec.Command(exe, dir).Start()
}
