package main

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"os/exec"
	"runtime"
	"strings"
)

// The app runs on Windows and everything else runs in the default WSL
// distro. These helpers reach into it with wsl.exe. On Linux (for
// development) the same commands run directly.

// dataDirScript prints SiteMan's data directory the way paths.Root finds it.
const dataDirScript = `printf %s "${SITEMAN_HOME:-${XDG_DATA_HOME:-$HOME/.local/share}/siteman}"`

// wsl runs a shell script in the default distro and returns its stdout.
func wsl(script string) (string, error) { return wslAs("", script) }

// wslRun runs a script (as root when asRoot) and returns stdout and stderr
// together, for setup steps whose output the app shows.
func wslRun(asRoot bool, script string) (string, error) {
	cmd := wslCmd(map[bool]string{true: "root"}[asRoot], script+" 2>&1")
	out, err := cmd.Output()
	return string(out), err
}

// wslStream runs a script and passes each output line to line as it comes.
// Progress output (rsync, downloads, imports) rewrites its line with "\r":
// replace is true when a line should replace the one before it.
func wslStream(asRoot bool, script string, line func(text string, replace bool)) error {
	cmd := wslCmd(map[bool]string{true: "root"}[asRoot], script+" 2>&1")
	out, err := cmd.StdoutPipe()
	if err != nil {
		return err
	}
	if err := cmd.Start(); err != nil {
		return err
	}
	readLines(out, line)
	return cmd.Wait()
}

// readLines splits r on "\n" and "\r". A line that follows one ended by
// "\r" replaces it; empty pieces are skipped.
func readLines(r io.Reader, line func(text string, replace bool)) {
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 64*1024), 1024*1024)
	var term byte
	sc.Split(func(data []byte, atEOF bool) (int, []byte, error) {
		for i, b := range data {
			if b == '\n' || b == '\r' {
				term = b
				return i + 1, data[:i], nil
			}
		}
		if atEOF && len(data) > 0 {
			term = '\n'
			return len(data), data, nil
		}
		return 0, nil, nil
	})
	prevCR := false
	for sc.Scan() {
		text := sc.Text()
		if strings.TrimSpace(text) == "" {
			continue
		}
		line(text, prevCR)
		prevCR = term == '\r'
	}
}

func wslCmd(user, script string) *exec.Cmd {
	var cmd *exec.Cmd
	if runtime.GOOS == "windows" {
		args := []string{}
		if user != "" {
			args = append(args, "-u", user) // root without a password prompt
		}
		cmd = exec.Command("wsl.exe", append(args, "-e", "sh", "-lc", script)...)
	} else {
		cmd = exec.Command("sh", "-lc", script)
	}
	hideWindow(cmd)
	return cmd
}

func wslAs(user, script string) (string, error) {
	cmd := wslCmd(user, script)
	out, err := cmd.Output()
	if ee, ok := err.(*exec.ExitError); ok {
		return "", fmt.Errorf("%v: %s", err, strings.TrimSpace(string(ee.Stderr)))
	}
	return string(out), err
}

// connection reads the API port and token from WSL.
func connection() (base, token string, err error) {
	dir, err := wsl(dataDirScript)
	if err != nil {
		return "", "", fmt.Errorf("can't reach WSL: %w", err)
	}
	dir = strings.TrimSpace(dir)
	tok, err := wsl("cat " + shq(dir+"/api-token"))
	if err != nil || strings.TrimSpace(tok) == "" {
		return "", "", fmt.Errorf("SiteMan isn't set up in WSL yet: run `siteman setup` there")
	}
	port := 53581
	if cfg, err := wsl("cat " + shq(dir+"/config.json")); err == nil {
		var c struct {
			Ports struct {
				API int `json:"api"`
			} `json:"ports"`
		}
		if json.Unmarshal([]byte(cfg), &c) == nil && c.Ports.API > 0 {
			port = c.Ports.API
		}
	}
	return fmt.Sprintf("http://127.0.0.1:%d", port), strings.TrimSpace(tok), nil
}

// distro is the default WSL distro's name, for \\wsl.localhost paths.
func distro() string {
	out, err := wsl(`printf %s "$WSL_DISTRO_NAME"`)
	if err != nil {
		return ""
	}
	return strings.TrimSpace(out)
}

// toLinuxPath turns a Windows path (\\wsl.localhost\Ubuntu\var\www\x or
// C:\x) into the path WSL sees.
func toLinuxPath(p string) (string, error) {
	if strings.HasPrefix(p, "/") {
		return p, nil
	}
	out, err := wsl("wslpath -u " + shq(p))
	return strings.TrimSpace(out), err
}

// toWindowsPath is the reverse, for opening a site's folder in Explorer.
func toWindowsPath(p string) string {
	if d := distro(); d != "" {
		return `\\wsl.localhost\` + d + strings.ReplaceAll(p, "/", `\`)
	}
	return p
}

// sitemanCmd runs the siteman CLI in WSL (doctor, php install ...).
func sitemanCmd(args ...string) (string, error) {
	quoted := make([]string, len(args))
	for i, a := range args {
		quoted[i] = shq(a)
	}
	return wsl("siteman " + strings.Join(quoted, " ") + " 2>&1")
}

// shq quotes s for sh.
func shq(s string) string { return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'" }

// wslInput runs a script as the WSL user with input on its stdin (for
// secrets, which stay off command lines) and returns stdout and stderr.
func wslInput(script, input string) (string, error) {
	cmd := wslCmd("", script+" 2>&1")
	cmd.Stdin = strings.NewReader(input)
	out, err := cmd.Output()
	return string(out), err
}
