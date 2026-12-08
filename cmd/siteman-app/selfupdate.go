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
func (u *ui) keepWSLCurrent() {
	src, err := bundled("siteman")
	if err != nil {
		return
	}
	want, err := fileSHA(src)
	if err != nil {
		return
	}
	got, err := wsl("test -x /usr/local/bin/siteman && sha256sum /usr/local/bin/siteman | cut -d' ' -f1")
	if err != nil || strings.TrimSpace(got) == "" {
		return // not set up yet: the Setup page does the first install
	}
	var prog dialog.Dialog
	show := func(text string) {
		fyne.Do(func() {
			if prog == nil {
				prog = dialog.NewCustomWithoutButtons("Updating SiteMan in WSL",
					container.NewVBox(widget.NewLabel(text), widget.NewProgressBarInfinite()), u.win)
				prog.Show()
			}
		})
	}
	var failed []string
	if strings.TrimSpace(got) != want {
		show("Installing the new version. This takes a few seconds.")
		name, err := wslUser()
		if err == nil {
			script := "install -m 755 \"$(wslpath -u " + shq(src) + ")\" /usr/local/bin/siteman"
			// Setup starts the service; leave it running only if it was,
			// or you asked for it to start with the app.
			running, _ := serviceEnabled()
			script += " && siteman setup --for " + shq(name)
			if running || u.autoStart() || u.keepRunning() {
				script += " && " + u.serviceScript(name, true)
			} else {
				script += " && systemctl disable --now siteman.service"
			}
			_, err = wslRun(true, script)
		}
		if err != nil {
			failed = append(failed, "update: "+err.Error())
		}
		_ = u.waitConnected(30 * time.Second)
	}
	if out, _ := wslRun(false, "siteman mail"); strings.Contains(out, "not installed") && !strings.Contains(out, "connect") {
		show("Installing Mailpit, which catches your sites' email.")
		if _, err := wslRun(false, "siteman mail install"); err != nil {
			failed = append(failed, "Mailpit: "+err.Error())
		}
	}
	fyne.Do(func() {
		if prog != nil {
			prog.Hide()
		}
		if len(failed) > 0 {
			dialog.ShowInformation("SiteMan", "Something didn't update by itself ("+strings.Join(failed, "; ")+"). Open Setup and press Start to finish.", u.win)
		}
	})
	u.refresh()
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
