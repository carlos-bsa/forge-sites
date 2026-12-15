package main

import (
	"crypto/sha256"
	"encoding/hex"
	"io"
	"os"
	"strings"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/widget"
)

// keepWSLCurrent runs when the app opens. Once Setup has run, it brings WSL
// in line with this copy of the app by itself, so a new build never needs a
// terminal or a second Setup: it installs the forgesites that ships next to
// ForgeSites.exe when WSL has an older one, re-runs the root part of setup and
// (re)starts the agent. It reports whether it did.
func (u *ui) keepWSLCurrent(s wslState) bool {
	if s.SHA == "" {
		return false // not set up yet: the Setup page does the first install
	}
	src, err := bundled("forgesites")
	if err != nil {
		return false
	}
	want, err := fileSHA(src)
	if err != nil || s.SHA == want {
		return false
	}
	var prog dialog.Dialog
	fyne.Do(func() {
		prog = dialog.NewCustomWithoutButtons("Updating ForgeSites in WSL",
			container.NewVBox(widget.NewLabel("Installing the new version. This takes a few seconds."), widget.NewProgressBarInfinite()), u.win)
		prog.Show()
	})
	script := "install -m 755 \"$(wslpath -u " + shq(src) + ")\" /usr/local/bin/forgesites"
	if !s.Active {
		script += " && " + u.partsConfigScript(s.User) // only the parts ticked on General
	}
	script += " && forgesites setup --for " + shq(s.User) + " && " + u.serviceScript(s.User, true)
	_, err = wslRun(true, script)
	fyne.Do(func() {
		prog.Hide()
		if err != nil {
			dialog.ShowInformation("ForgeSites", "The new version didn't install by itself ("+err.Error()+"). Open Setup and press Start to finish.", u.win)
		}
	})
	return err == nil
}

// ensureMailpit installs Mailpit when it is missing, in the background.
func (u *ui) ensureMailpit(s wslState) {
	if s.SHA == "" {
		return
	}
	if out, _ := wslRun(false, "forgesites mail"); strings.Contains(out, "not installed") && !strings.Contains(out, "connect") {
		_, _ = wslRun(false, "forgesites mail install")
	}
}

func fileSHA(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}
