//go:build windows

package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
)

// hideWindow keeps console windows from flashing for wsl.exe and friends.
func hideWindow(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: 0x08000000} // CREATE_NO_WINDOW
}

// openPath opens a URL or folder with its default program.
func openPath(p string) error {
	cmd := exec.Command("explorer.exe", p)
	return cmd.Start()
}

// installHelper runs siteman-helper.exe install elevated (one UAC prompt).
func installHelper() error {
	self, err := os.Executable()
	if err != nil {
		return err
	}
	helper := filepath.Join(filepath.Dir(self), "siteman-helper.exe")
	if _, err := os.Stat(helper); err != nil {
		return fmt.Errorf("siteman-helper.exe should be next to SiteMan.exe (%s)", helper)
	}
	ps := fmt.Sprintf(`$p = Start-Process -FilePath '%s' -ArgumentList 'install' -Verb RunAs -Wait -PassThru; exit $p.ExitCode`,
		strings.ReplaceAll(helper, "'", "''"))
	cmd := exec.Command("powershell", "-NoProfile", "-Command", ps)
	hideWindow(cmd)
	if out, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("helper install failed or was cancelled: %v %s", err, strings.TrimSpace(string(out)))
	}
	return nil
}

// trustCA adds the local CA to the current user's Trusted Root store.
// Windows shows its own confirmation; no admin rights are needed.
func trustCA(pem []byte) error {
	f, err := os.CreateTemp("", "siteman-ca-*.crt")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	if _, err := f.Write(pem); err != nil {
		return err
	}
	f.Close()
	cmd := exec.Command("certutil", "-user", "-addstore", "Root", f.Name())
	hideWindow(cmd)
	if out, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("certutil: %v %s", err, strings.TrimSpace(string(out)))
	}
	return nil
}

// writeSitesFile feeds the helper's hosts fallback.
func writeSitesFile(names []string) {
	path := filepath.Join(os.Getenv("ProgramData"), "SiteMan", "sites.txt")
	if _, err := os.Stat(filepath.Dir(path)); err != nil {
		return // helper not installed
	}
	body := "# Site names for the hosts fallback, written by SiteMan.\r\n" + strings.Join(names, "\r\n") + "\r\n"
	if old, err := os.ReadFile(path); err == nil && string(old) == body {
		return
	}
	_ = os.WriteFile(path, []byte(body), 0o644)
}

// restartWSL stops every WSL distro so a wsl.conf change applies.
func restartWSL() error {
	cmd := exec.Command("wsl.exe", "--shutdown")
	hideWindow(cmd)
	if out, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("wsl --shutdown: %v %s", err, strings.TrimSpace(string(out)))
	}
	return nil
}
