// Package claude installs Claude Code in WSL and connects it to ForgeSites'
// MCP server (`forgesites mcp`), so Claude can see and work with the sites.
package claude

import (
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
)

// InstallURL is Claude Code's official native installer.
var InstallURL = "https://claude.ai/install.sh"

// ServerName is ForgeSites' name in Claude Code's MCP list.
const ServerName = "forgesites"

// oldServerName is the entry SiteMan added before the rename. It still works
// (/usr/local/bin/siteman links to forgesites); Connect replaces it.
const oldServerName = "siteman"

// Find returns the claude binary: on PATH, else where its installers put it
// (a login shell's PATH often lacks ~/.local/bin or nvm's folders).
func Find() string {
	if p, err := exec.LookPath("claude"); err == nil {
		return p
	}
	home, _ := os.UserHomeDir()
	cands := []string{
		filepath.Join(home, ".local", "bin", "claude"),
		filepath.Join(home, ".claude", "local", "claude"),
		filepath.Join(home, ".npm-global", "bin", "claude"),
	}
	if m, _ := filepath.Glob(filepath.Join(home, ".nvm", "versions", "node", "*", "bin", "claude")); len(m) > 0 {
		cands = append(cands, m...)
	}
	for _, c := range cands {
		if st, err := os.Stat(c); err == nil && !st.IsDir() {
			return c
		}
	}
	return ""
}

// Status is Claude Code's state for the app.
type Status struct {
	Installed bool   `json:"installed"`
	Path      string `json:"path,omitempty"`
	Version   string `json:"version,omitempty"`
	Connected bool   `json:"connected"` // ForgeSites is in its MCP servers
	Error     string `json:"error,omitempty"`
}

var versionRe = regexp.MustCompile(`\d+\.\d+\.\d+`)

// GetStatus checks Claude Code and whether ForgeSites is connected.
func GetStatus() Status {
	st := Status{Path: Find()}
	st.Installed = st.Path != ""
	if !st.Installed {
		return st
	}
	out, err := exec.Command(st.Path, "--version").CombinedOutput()
	if err != nil {
		st.Error = strings.TrimSpace(string(out))
		return st
	}
	st.Version = versionRe.FindString(string(out))
	st.Connected = exec.Command(st.Path, "mcp", "get", ServerName).Run() == nil ||
		exec.Command(st.Path, "mcp", "get", oldServerName).Run() == nil
	return st
}

// Install runs the official installer (into ~/.local/bin).
func Install(w io.Writer) error {
	if _, err := exec.LookPath("curl"); err != nil {
		return errors.New("curl is missing")
	}
	fmt.Fprintln(w, "Installing Claude Code from", InstallURL)
	cmd := exec.Command("bash", "-c", `set -o pipefail; curl -fsSL "$1" | bash`, "install", InstallURL)
	cmd.Stdout, cmd.Stderr = w, w
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("installing Claude Code failed: %v", err)
	}
	return nil
}

// Update updates Claude Code with its own updater.
func Update(w io.Writer) error {
	p := Find()
	if p == "" {
		return errors.New("Claude Code isn't installed")
	}
	cmd := exec.Command(p, "update")
	cmd.Stdout, cmd.Stderr = w, w
	return cmd.Run()
}

// Connect adds ForgeSites' MCP server to Claude Code for every project.
func Connect(w io.Writer, forgesites string) error {
	p := Find()
	if p == "" {
		return errors.New("Claude Code isn't installed")
	}
	_ = exec.Command(p, "mcp", "remove", "--scope", "user", ServerName).Run() // replace an old entry
	_ = exec.Command(p, "mcp", "remove", "--scope", "user", oldServerName).Run()
	cmd := exec.Command(p, "mcp", "add", "--scope", "user", ServerName, "--", forgesites, "mcp")
	cmd.Stdout, cmd.Stderr = w, w
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("claude mcp add: %v", err)
	}
	return nil
}

// Disconnect removes ForgeSites from Claude Code.
func Disconnect(w io.Writer) error {
	p := Find()
	if p == "" {
		return errors.New("Claude Code isn't installed")
	}
	_ = exec.Command(p, "mcp", "remove", "--scope", "user", oldServerName).Run()
	cmd := exec.Command(p, "mcp", "remove", "--scope", "user", ServerName)
	cmd.Stdout, cmd.Stderr = w, w
	return cmd.Run()
}
