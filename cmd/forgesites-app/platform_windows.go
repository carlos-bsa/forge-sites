//go:build windows

package main

import (
	"crypto/x509"
	"encoding/pem"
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
	if strings.HasPrefix(p, "http://") || strings.HasPrefix(p, "https://") {
		// explorer.exe drops a URL with a query (?db=...) and opens File
		// Explorer instead; the URL handler gives it to the default browser.
		return exec.Command("rundll32.exe", "url.dll,FileProtocolHandler", p).Start()
	}
	cmd := exec.Command("explorer.exe", p)
	return cmd.Start()
}

// installHelper runs forgesites-helper.exe install elevated (one UAC prompt).
func installHelper() error { return runHelper("install") }

// uninstallHelper removes the helper service, NRPT rule and hosts block.
func uninstallHelper() error { return runHelper("uninstall") }

func runHelper(verb string) error {
	self, err := os.Executable()
	if err != nil {
		return err
	}
	helper := filepath.Join(filepath.Dir(self), "forgesites-helper.exe")
	if _, err := os.Stat(helper); err != nil {
		return fmt.Errorf("forgesites-helper.exe should be next to ForgeSites.exe (%s)", helper)
	}
	ps := fmt.Sprintf(`$p = Start-Process -FilePath '%s' -ArgumentList '%s' -Verb RunAs -Wait -PassThru; exit $p.ExitCode`,
		strings.ReplaceAll(helper, "'", "''"), verb)
	cmd := exec.Command("powershell", "-NoProfile", "-Command", ps)
	hideWindow(cmd)
	if out, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("helper "+verb+" failed or was cancelled: %v %s", err, strings.TrimSpace(string(out)))
	}
	return nil
}

// trustCA adds the local CA to the current user's Trusted Root store.
// Windows shows its own confirmation; no admin rights are needed.
func trustCA(pem []byte) error {
	f, err := os.CreateTemp("", "forgesites-ca-*.crt")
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
	path := filepath.Join(os.Getenv("ProgramData"), "ForgeSites", "sites.txt")
	if oldHelper() {
		path = filepath.Join(os.Getenv("ProgramData"), "SiteMan", "sites.txt") // until it's renamed
	}
	if _, err := os.Stat(filepath.Dir(path)); err != nil {
		return // helper not installed
	}
	body := "# Site names for the hosts fallback, written by ForgeSites.\r\n" + strings.Join(names, "\r\n") + "\r\n"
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

// untrustCA removes the local CA from the user's Trusted Root store.
func untrustCA(pemData []byte) error {
	block, _ := pem.Decode(pemData)
	if block == nil {
		return fmt.Errorf("no certificate")
	}
	cert, err := x509.ParseCertificate(block.Bytes)
	if err != nil {
		return err
	}
	cmd := exec.Command("certutil", "-user", "-delstore", "Root", cert.SerialNumber.Text(16))
	hideWindow(cmd)
	if out, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("certutil: %v %s", err, strings.TrimSpace(string(out)))
	}
	return nil
}

// openTerminal opens a WSL shell in dir (Windows Terminal when present).
func openTerminal(dir string) error {
	if _, err := exec.LookPath("wt.exe"); err == nil {
		return exec.Command("wt.exe", "wsl.exe", "--cd", dir).Start()
	}
	return exec.Command("cmd", "/c", "start", "wsl.exe", "--cd", dir).Start()
}

const runKey = `HKCU\Software\Microsoft\Windows\CurrentVersion\Run`

// runValue is the sign-in start's name; oldRunValue was SiteMan's, which
// refreshStartup renames.
const (
	runValue    = "ForgeSites"
	oldRunValue = "SiteMan"
)

func startupEnabled() bool {
	cmd := exec.Command("reg", "query", runKey, "/v", runValue)
	hideWindow(cmd)
	return cmd.Run() == nil
}

// setStartup opens ForgeSites at sign-in, or stops doing so.
func setStartup(on bool) error {
	var cmd *exec.Cmd
	if on {
		self, err := os.Executable()
		if err != nil {
			return err
		}
		cmd = exec.Command("reg", "add", runKey, "/v", runValue, "/t", "REG_SZ", "/d", `"`+self+`"`, "/f")
	} else {
		if !startupEnabled() {
			return nil
		}
		cmd = exec.Command("reg", "delete", runKey, "/v", runValue, "/f")
	}
	hideWindow(cmd)
	if out, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("reg: %v %s", err, strings.TrimSpace(string(out)))
	}
	return nil
}

// refreshStartup points the sign-in start at this .exe, under its new name.
// Before the rename it ran SiteMan.exe, which the installer removes.
func refreshStartup() {
	old := exec.Command("reg", "query", runKey, "/v", oldRunValue)
	hideWindow(old)
	if old.Run() == nil {
		if setStartup(true) == nil {
			del := exec.Command("reg", "delete", runKey, "/v", oldRunValue, "/f")
			hideWindow(del)
			_ = del.Run()
		}
		return
	}
	if startupEnabled() {
		_ = setStartup(true)
	}
}

// oldHelper reports whether the .test helper is still the one SiteMan
// installed (0.21.0 and older). Home offers to rename it: Windows asks for
// permission once, as for the first install.
func oldHelper() bool {
	pd := os.Getenv("ProgramData")
	_, errOld := os.Stat(filepath.Join(pd, "SiteMan"))
	_, errNew := os.Stat(filepath.Join(pd, "ForgeSites"))
	return errOld == nil && errNew != nil
}
