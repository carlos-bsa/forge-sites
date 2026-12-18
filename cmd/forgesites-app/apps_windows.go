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

// forgeDBExe is the program ForgeDB's setup registered for forgedb://
// links, "" when it isn't installed.
func forgeDBExe() string {
	k, err := registry.OpenKey(registry.CLASSES_ROOT, `forgedb\shell\open\command`, registry.QUERY_VALUE)
	if err != nil {
		return ""
	}
	cmd, _, err := k.GetStringValue("")
	k.Close()
	if err != nil {
		return ""
	}
	exe := commandProgram(cmd)
	if _, err := os.Stat(exe); exe == "" || err != nil {
		return ""
	}
	return exe
}

func forgeDBInstalled() bool { return forgeDBExe() != "" }

// openForgeDB hands a forgedb://open?... link to ForgeDB's program itself, as
// its registered command does (a running ForgeDB takes it). Going through
// rundll32's URL handler opened nothing on Carlos's machine (0.22.7).
func openForgeDB(link string) error {
	exe := forgeDBExe()
	if exe == "" {
		return errors.New("ForgeDB isn't installed")
	}
	return exec.Command(exe, link).Start()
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
