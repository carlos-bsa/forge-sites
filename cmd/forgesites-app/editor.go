package main

import (
	_ "embed"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/dialog"
)

//go:embed icons/code.svg
var codeSVG []byte

// codeIcon is "<>", for the button that opens a site in your editor.
var codeIcon = fyne.NewStaticResource("code.svg", codeSVG)

//go:embed icons/git.svg
var gitSVG []byte

// gitIcon is a branch, for the button that opens a site in ForgeGIT.
var gitIcon = fyne.NewStaticResource("git.svg", gitSVG)

// editors are the code editors ForgeSites can open a site in.
var editors = []string{"VS Code", "PhpStorm", "Cursor"}

const editorKey = "editor"

// editor is the one picked on the General page (VS Code by default).
func (u *ui) editor() string {
	e := u.app.Preferences().StringWithFallback(editorKey, "VS Code")
	for _, x := range editors {
		if x == e {
			return e
		}
	}
	return "VS Code"
}

// openCode opens a site's folder in your editor. VS Code and Cursor open it
// through WSL (their WSL extension); PhpStorm opens the \\wsl.localhost path.
func (u *ui) openCode(dir string) {
	ed := u.editor()
	go func() {
		var err error
		var out string
		switch ed {
		case "PhpStorm":
			err = openPhpStorm(dir)
		default:
			cli := map[string]string{"VS Code": "code", "Cursor": "cursor"}[ed]
			out, err = wsl("cd " + shq(dir) + " && " + cli + " .")
		}
		if err != nil {
			fyne.Do(func() {
				msg := map[string]string{
					"VS Code":  "Couldn't start VS Code from WSL. Install VS Code on Windows with its WSL extension, then try again.",
					"Cursor":   "Couldn't start Cursor from WSL. Install Cursor on Windows and run it once, then try again.",
					"PhpStorm": "Couldn't find PhpStorm. Install it (JetBrains Toolbox works), or pick another editor on the General page.",
				}[ed]
				if detail := strings.TrimSpace(out); detail != "" {
					msg += "\n\n" + shorten(detail, 200)
				} else {
					msg += "\n\n" + err.Error()
				}
				dialog.ShowInformation(ed, msg, u.win)
			})
		}
	}()
}

// openPhpStorm starts PhpStorm on Windows with the folder's WSL path.
func openPhpStorm(dir string) error {
	bin := findPhpStorm()
	if bin == "" {
		return errors.New("PhpStorm isn't installed")
	}
	target := dir
	if runtime.GOOS == "windows" {
		target = toWindowsPath(dir)
	}
	cmd := exec.Command(bin, target)
	hideWindow(cmd)
	return cmd.Start()
}

// findPhpStorm looks on PATH, in JetBrains Toolbox's scripts and in the
// usual install folders.
func findPhpStorm() string {
	for _, name := range []string{"phpstorm64.exe", "phpstorm.cmd", "phpstorm.exe", "phpstorm.sh", "phpstorm"} {
		if p, err := exec.LookPath(name); err == nil {
			return p
		}
	}
	if runtime.GOOS != "windows" {
		return ""
	}
	local := os.Getenv("LOCALAPPDATA")
	var patterns []string
	if local != "" {
		patterns = append(patterns,
			filepath.Join(local, "JetBrains", "Toolbox", "scripts", "phpstorm.cmd"),
			filepath.Join(local, "Programs", "PhpStorm*", "bin", "phpstorm64.exe"),
			filepath.Join(local, "JetBrains", "Toolbox", "apps", "PhpStorm", "*", "*", "bin", "phpstorm64.exe"),
			filepath.Join(local, "JetBrains", "Toolbox", "apps", "PhpStorm", "*", "bin", "phpstorm64.exe"),
		)
	}
	for _, pf := range []string{os.Getenv("ProgramFiles"), os.Getenv("ProgramFiles(x86)")} {
		if pf != "" {
			patterns = append(patterns, filepath.Join(pf, "JetBrains", "PhpStorm*", "bin", "phpstorm64.exe"))
		}
	}
	for _, pat := range patterns {
		if m, _ := filepath.Glob(pat); len(m) > 0 {
			return m[len(m)-1] // the newest version sorts last
		}
	}
	return ""
}
