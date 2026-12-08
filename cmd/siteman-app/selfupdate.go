package main

import (
	"crypto/sha256"
	"encoding/hex"
	"io"
	"os"
	"strings"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/widget"
)

// keepWSLCurrent runs when the app opens. Once Setup has run, it brings WSL
// in line with this copy of the app by itself, so a new build never needs a
// terminal or a second Setup: it installs the siteman that ships next to
// SiteMan.exe when WSL has an older one (and re-runs the root part of setup,
// which restarts the service and fixes its files), and installs Mailpit when
// it is missing.
func (u *ui) keepWSLCurrent(s wslState, started bool) {
	if s.SHA == "" {
		return // not set up yet: the Setup page does the first install
	}
	src, err := bundled("siteman")
	if err != nil {
		return
	}
	want, err := fileSHA(src)
	if err != nil || s.SHA == want {
		return
	}
	var prog dialog.Dialog
	fyne.Do(func() {
		prog = dialog.NewCustomWithoutButtons("Updating SiteMan in WSL",
			container.NewVBox(widget.NewLabel("Installing the new version. This takes a few seconds."), widget.NewProgressBarInfinite()), u.win)
		prog.Show()
	})
	// Setup starts the service; leave it running only if it was, or you
	// asked for it to start with the app.
	run := s.Active || started || u.autoStart()
	script := "install -m 755 \"$(wslpath -u " + shq(src) + ")\" /usr/local/bin/siteman" +
		" && siteman setup --for " + shq(s.User)
	if run {
		script += " && " + u.serviceScript(s.User, true)
	} else {
		script += " && systemctl stop siteman.service"
		if !u.keepRunning() {
			script += " && systemctl disable siteman.service"
		}
	}
	_, err = wslRun(true, script)
	if err == nil && run {
		_ = u.waitConnected(15 * time.Second) // only when SiteMan should answer
	}
	fyne.Do(func() {
		prog.Hide()
		if err != nil {
			dialog.ShowInformation("SiteMan", "The new version didn't install by itself ("+err.Error()+"). Open Setup and press Start to finish.", u.win)
		}
	})
}

// ensureMailpit installs Mailpit when it is missing, in the background.
func (u *ui) ensureMailpit(s wslState) {
	if s.SHA == "" {
		return
	}
	if out, _ := wslRun(false, "siteman mail"); strings.Contains(out, "not installed") && !strings.Contains(out, "connect") {
		_, _ = wslRun(false, "siteman mail install")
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
