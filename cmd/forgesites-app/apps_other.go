//go:build !windows

package main

import (
	"errors"
	"os/exec"
)

// ForgeDB and ForgeGIT are Windows apps for now.

func forgeDBInstalled() bool { return false }

func openForgeDB(link string) error { return exec.Command("xdg-open", link).Start() }

func forgeGITExe() string { return "" }

func openForgeGIT(string) error { return errors.New("ForgeGIT is a Windows app") }
