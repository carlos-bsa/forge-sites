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

// serviceEnabled reports whether SiteMan's service is switched on in WSL.
// Only an explicit "disabled" (Stop SiteMan) counts as off.
func serviceEnabled() (bool, error) {
	name, err := wslUser()
	if err != nil {
		return false, err
	}
	out, _ := wsl("systemctl is-enabled siteman@" + shq(name) + ".service 2>/dev/null")
	return strings.TrimSpace(out) != "disabled", nil
}

func (u *ui) setService(on bool) {
	title, verb, done := "Stopping SiteMan", "disable --now", "SiteMan is stopped. Lando can use ports 80 and 443 now. Press Start SiteMan to bring your sites back."
	if on {
		title, verb, done = "Starting SiteMan", "enable --now", "SiteMan is running."
	}
	u.runLong(title, func() (string, error) {
		name, err := wslUser()
		if err != nil {
			return "", err
		}
		out, err := wslRun(true, "systemctl "+verb+" siteman@"+shq(name)+".service")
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
		dialog.ShowConfirm("Stop SiteMan?", "Your .test sites and Mailpit stop until you start SiteMan again, so Lando can use ports 80 and 443. Nothing is deleted.", func(ok bool) {
			if ok {
				u.setService(false)
			}
		}, u.win)
	})
}
