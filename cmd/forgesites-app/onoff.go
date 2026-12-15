package main

import (
	"strings"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/widget"
)

// ForgeSites and Lando both want ports 80 and 443, so only one can serve at a
// time. Stop turns ForgeSites off and keeps it off (also after a restart of
// WSL or Windows) until Start, so Lando can run; your sites, databases and
// settings stay as they are.

// serviceEnabled reports whether ForgeSites' service is running in WSL.
func serviceEnabled() (bool, error) {
	out, err := wsl("systemctl is-active forgesites.service 2>/dev/null; true")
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

// autoStartKey was 0.7's "Start ForgeSites when the app opens"; now the
// default for General's per-part ticks (see startPart).
const autoStartKey = "autoStartService"

// keepRunning is General's "Start ForgeSites with WSL" (the preference kept its
// old name). Closing the app never stops ForgeSites.
func (u *ui) keepRunning() bool { return u.app.Preferences().Bool(keepRunningKey) }

// serviceScript starts or stops the service. Started by the app, it doesn't
// start with WSL by itself, unless "Start ForgeSites with WSL" is on.
func (u *ui) serviceScript(name string, on bool) string {
	unit := "forgesites.service"
	switch {
	case on && u.keepRunning():
		return "systemctl enable --now " + unit
	case on:
		return "systemctl disable " + unit + " >/dev/null 2>&1; systemctl start " + unit
	}
	return "systemctl stop " + unit
}

func (u *ui) setService(on bool) {
	title, done := "Stopping ForgeSites", "ForgeSites is stopped, with all its parts. Press Start ForgeSites (or reopen the app) to bring it back."
	if on {
		title, done = "Starting ForgeSites", "ForgeSites is running."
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

// onOffButton is Stop ForgeSites when it runs, Start ForgeSites when it is off.
func (u *ui) onOffButton() fyne.CanvasObject {
	if u.stopped {
		b := widget.NewButton("Start ForgeSites", func() { u.setService(true) })
		b.Importance = widget.HighImportance
		return b
	}
	return widget.NewButton("Stop ForgeSites", func() {
		dialog.ShowConfirm("Stop ForgeSites?", "ForgeSites and all its parts stop until you start it again or reopen the app. To free ports for Lando, Stop All on Home is enough. Nothing is deleted.", func(ok bool) {
			if ok {
				u.setService(false)
			}
		}, u.win)
	})
}
