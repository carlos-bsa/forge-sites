package main

import (
	"fmt"
	"strconv"
	"strings"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/widget"

	"forgesites/internal/api"
)

// usesDefaultPorts reports whether ForgeSites wants 80 or 443, the ports other
// web servers take by default.
func (u *ui) usesDefaultPorts() bool {
	return u.st.Settings.HTTPPort == 80 || u.st.Settings.HTTPSPort == 443
}

// setOtherWeb stops (and keeps off) or starts another web server in WSL.
func (u *ui) setOtherWeb(s api.WebService, on bool) {
	run := func() {
		verb, title := "disable --now", "Stopping "+s.Label
		if on {
			verb, title = "enable --now", "Starting "+s.Label
		}
		u.runLong(title, func() (string, error) {
			out, err := wslRun(true, "systemctl "+verb+" "+shq(s.Name)+".service")
			if err == nil {
				out = strings.TrimSpace(out + "\n" + s.Label + map[bool]string{true: " is running.", false: " is stopped and stays off until you start it here."}[on])
				// ForgeSites may have failed to take the port while it was busy.
				if !on {
					_, _ = wslRun(true, "systemctl restart forgesites.service")
				}
			}
			return out, err
		})
	}
	if on && u.usesDefaultPorts() {
		dialog.ShowConfirm("Start "+s.Label+"?",
			s.Label+" normally uses port 80, which ForgeSites uses too, so one of them won't be able to serve. Change ForgeSites' ports on the General page first to run both.",
			func(ok bool) {
				if ok {
					run()
				}
			}, u.win)
		return
	}
	run()
}

// otherWebProblems are Home banners for web servers holding ForgeSites' ports.
func (u *ui) otherWebProblems() []problem {
	if !u.usesDefaultPorts() || !u.st.Parts.Web {
		return nil
	}
	var out []problem
	for _, s := range u.st.OtherWeb {
		if !s.Running {
			continue
		}
		s := s
		b := widget.NewButton("Stop "+s.Label, func() { u.setOtherWeb(s, false) })
		b.Importance = widget.HighImportance
		out = append(out, problem{s.Label + " is running in WSL",
			s.Label + " usually holds port 80 or 443, which ForgeSites needs for your .test sites. Stop it, or give ForgeSites other ports on the General page.", b})
	}
	return out
}

// webSettings is General's "Web server" section: other web servers in WSL
// with Stop/Start, and the ports ForgeSites serves on.
func (u *ui) webSettings() []fyne.CanvasObject {
	set := u.st.Settings
	var rows []fyne.CanvasObject
	for _, s := range u.st.OtherWeb {
		s := s
		state := "Stopped"
		if s.Running {
			state = "Running"
		}
		if s.Enabled {
			state += " · starts with WSL"
		}
		var b *widget.Button
		if s.Running {
			b = widget.NewButton("Stop", func() { u.setOtherWeb(s, false) })
			if u.usesDefaultPorts() {
				b.Importance = widget.HighImportance
			}
		} else {
			b = widget.NewButton("Start", func() { u.setOtherWeb(s, true) })
		}
		rows = append(rows, container.NewBorder(nil, nil,
			container.NewHBox(dot(s.Running), widget.NewLabelWithStyle(s.Label, fyne.TextAlignLeading, fyne.TextStyle{Bold: true})),
			container.NewHBox(note(state), b)))
	}
	var out []fyne.CanvasObject
	if len(rows) > 0 {
		out = append(out, section("Other web servers in WSL", rows...),
			muted("Installed before ForgeSites. Stop keeps them off, even after WSL restarts, until you press Start. Nothing is uninstalled."))
	}

	httpE, httpsE := widget.NewEntry(), widget.NewEntry()
	httpE.SetText(strconv.Itoa(set.HTTPPort))
	httpsE.SetText(strconv.Itoa(set.HTTPSPort))
	size := fyne.NewSize(110, 38)
	save := widget.NewButton("Save Ports", func() {
		hp, err1 := strconv.Atoi(strings.TrimSpace(httpE.Text))
		sp, err2 := strconv.Atoi(strings.TrimSpace(httpsE.Text))
		if err1 != nil || err2 != nil {
			dialog.ShowError(fmt.Errorf("ports are numbers, such as 8080 and 8443"), u.win)
			return
		}
		if hp == set.HTTPPort && sp == set.HTTPSPort {
			return
		}
		msg := fmt.Sprintf("Your sites move to http://<site>.%s:%d and https://<site>.%s:%d. WordPress sites' local config files are updated, and Pantheon pulls use the new address.", set.TLD, hp, set.TLD, sp)
		if hp == 80 && sp == 443 {
			msg = "Your sites go back to plain .test addresses with no port."
		}
		dialog.ShowConfirm("Change ForgeSites' ports?", msg, func(ok bool) {
			if ok {
				u.call("POST", "/v1/settings", map[string]int{"http_port": hp, "https_port": sp})
			}
		}, u.win)
	})
	reset := widget.NewButton("Use 80 and 443", func() { httpE.SetText("80"); httpsE.SetText("443") })
	reset.Importance = widget.LowImportance
	out = append(out, section("Ports",
		kv("HTTP", container.NewGridWrap(size, httpE)),
		kv("HTTPS", container.NewGridWrap(size, httpsE)),
		container.NewHBox(save, reset),
		muted("80 and 443 give plain addresses like https://acme.test. Pick others, such as 8080 and 8443, to run ForgeSites next to Apache, nginx or Lando; addresses then end in the port."),
	))
	return out
}
