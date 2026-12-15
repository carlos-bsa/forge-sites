//go:build !windows

package main

import (
	"errors"
	"os/exec"
)

// On Linux the app is only for development; Windows-only steps say so.

func hideWindow(*exec.Cmd) {}

func openPath(p string) error { return exec.Command("xdg-open", p).Start() }

func installHelper() error { return errors.New("the .test helper is for Windows") }

func trustCA([]byte) error { return errors.New("trusting the certificate from the app is for Windows") }

func writeSitesFile([]string) {}

func restartWSL() error { return errors.New("restart WSL from Windows: wsl --shutdown") }

func uninstallHelper() error { return errors.New("the .test helper is for Windows") }

func untrustCA([]byte) error { return nil }

func openTerminal(dir string) error {
	cmd := exec.Command("x-terminal-emulator")
	cmd.Dir = dir
	return cmd.Start()
}

func startupEnabled() bool { return false }

func refreshStartup() {}

func oldHelper() bool { return false }

func setStartup(on bool) error {
	if on {
		return errors.New("starting at sign-in is set up on Windows")
	}
	return nil
}
