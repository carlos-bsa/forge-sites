package main

import (
	"strings"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/widget"
)

// SiteMan and Lando both want ports 80 and 443, so only one can serve at a
// time. Stop turns SiteMan off and keeps it off (also after a restart of
// WSL or Windows) until Start, so Lando can run; your sites, databases and
// settings stay as they are.

// serviceEnabled reports whether SiteMan's service is running in WSL. The
// app starts it when it opens and stops it when it closes (unless "Keep
// SiteMan running" is on), so it doesn't hold ports 80 and 443 otherwise.
func serviceEnabled() (bool, error) {
	out, err := wsl("systemctl is-active siteman.service 2>/dev/null; true")
	if err != nil {
		return false, err
	}
	switch strings.TrimSpace(out) {
	case "active", "activating", "reloading", "":
		return true, nil // "" is a WSL without systemd: nothing to go by
	}
	return false, nil
}

const keepRunningKey = "keepRunning"

const autoStartKey = "autoStartService"

// autoStart is General's "Start SiteMan when the app opens" (off by default:
// you press Start SiteMan).
func (u *ui) autoStart() bool { return u.app.Preferences().Bool(autoStartKey) }

// keepRunning is General's "Keep SiteMan running when the app is closed".
func (u *ui) keepRunning() bool { return u.app.Preferences().Bool(keepRunningKey) }

// serviceScript starts or stops the service. Started by the app, it doesn't
// start with WSL by itself, unless "Keep SiteMan running" is on.
func (u *ui) serviceScript(name string, on bool) string {
	unit := "siteman.service"
	switch {
	case on && u.keepRunning():
		return "systemctl enable --now " + unit
	case on:
		return "systemctl disable " + unit + " >/dev/null 2>&1; systemctl start " + unit
	}
	return "systemctl stop " + unit
}

// startWithApp starts SiteMan when the app opens, if you asked for that
// (quietly; Setup handles a SiteMan that isn't installed yet).
func (u *ui) startWithApp() {
	if !u.autoStart() && !u.keepRunning() {
		return
	}
	name, err := wslUser()
	if err != nil {
		return
	}
	if out, _ := wsl("systemctl cat siteman.service >/dev/null 2>&1 && echo yes"); strings.TrimSpace(out) != "yes" {
		return
	}
	_, _ = wslRun(true, u.serviceScript(name, true))
}

// stopWithApp stops SiteMan as the app closes, freeing ports 80 and 443.
func (u *ui) stopWithApp() {
	if u.keepRunning() {
		return
	}
	if name, err := wslUser(); err == nil {
		_, _ = wslRun(true, u.serviceScript(name, false))
	}
}

func (u *ui) setService(on bool) {
	title, done := "Stopping SiteMan", "SiteMan is stopped. Lando can use ports 80 and 443 now. Press Start SiteMan to bring your sites back."
	if on {
		title, done = "Starting SiteMan", "SiteMan is running."
	}
	u.runLong(title, func() (string, error) {
		name, err := wslUser()
		if err != nil {
			return "", err
		}
		out, err := wslRun(true, u.serviceScript(name, on))
		if err == nil {
			u.mu.Lock()
			u.stopped = !on
			if !on {
				u.client = nil
			}
			u.mu.Unlock()
			out = strings.TrimSpace(out + "\n" + done)
		}
		return out, err
	})
}

// onOffButton is Stop SiteMan when it runs, Start SiteMan when it is off.
func (u *ui) onOffButton() fyne.CanvasObject {
	if u.stopped {
		b := widget.NewButton("Start SiteMan", func() { u.setService(true) })
		b.Importance = widget.HighImportance
		return b
	}
	return widget.NewButton("Stop SiteMan", func() {
		dialog.ShowConfirm("Stop SiteMan?", "Your .test sites and Mailpit stop until you start SiteMan again (or reopen the app), so Lando can use ports 80 and 443. Nothing is deleted.", func(ok bool) {
			if ok {
				u.setService(false)
			}
		}, u.win)
	})
}
