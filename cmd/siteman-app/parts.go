package main

import (
	"fmt"
	"strings"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	"siteman/internal/api"
)

// SiteMan is one service in WSL with two layers: the agent (API, sites,
// logs, snapshots, Pantheon), which holds no ports and starts with the app,
// and the parts below, each switched on and off on Home. WSL remembers
// their state; closing the app changes nothing.

// optional parts (Redis, Elasticsearch) stay out of Start All and default
// to off on General.
type partInfo struct {
	key, label, hint string
	optional         bool
}

var partList = []partInfo{
	{"web", "Web server (Caddy)", "Serves your .test sites on SiteMan's ports", false},
	{"dns", ".test DNS", "Resolves .test names inside WSL", false},
	{"php", "PHP", "One PHP-FPM per version your sites use", false},
	{"mail", "Mailpit", "Catches the email your sites send", false},
	{"redis", "Redis", "Object cache for the sites that use it", true},
	{"search", "Elasticsearch", "Search for ElasticPress; about 1 GB of memory", true},
}

const partKeyPrefix = "startPart."

// startPart is General's "Start when the app opens" tick for a part. 0.7's
// "Start SiteMan when the app opens" meant all of them.
func (u *ui) startPart(key string) bool {
	p := u.app.Preferences()
	fallback := p.Bool(autoStartKey)
	for _, x := range partList {
		if x.key == key && x.optional {
			fallback = false
		}
	}
	return p.BoolWithFallback(partKeyPrefix+key, fallback)
}

func onOff(on bool) string { return map[bool]string{true: "on", false: "off"}[on] }

// partsConfigScript (run as root) writes which parts start with the app,
// before the agent starts, so the others never start at all.
func (u *ui) partsConfigScript(user string) string {
	var args []string
	for _, p := range partList {
		args = append(args, p.key+"="+onOff(u.startPart(p.key)))
	}
	return "su - " + shq(user) + " -c " + shq("siteman parts --config "+strings.Join(args, " "))
}

// startAgent starts SiteMan's agent as the app opens, with the parts ticked
// on General.
func (u *ui) startAgent(s wslState) bool {
	if !s.SystemdOK || !s.Unit || s.Active || s.User == "" {
		return false
	}
	_, err := wslRun(true, u.partsConfigScript(s.User)+" && "+u.serviceScript(s.User, true))
	return err == nil
}

// setParts switches parts on or off through the agent, then refreshes.
func (u *ui) setParts(want map[string]bool, then func() error) {
	u.mu.Lock()
	c := u.client
	u.mu.Unlock()
	if c == nil {
		dialog.ShowInformation("SiteMan", "SiteMan isn't answering yet. Try again in a moment.", u.win)
		return
	}
	go func() {
		var st api.Status
		err := c.Do("POST", "/v1/parts", want, &st)
		if err == nil && then != nil {
			err = then()
		}
		if err != nil {
			fyne.Do(func() { dialog.ShowError(err, u.win) })
		}
		u.refresh()
	}()
}

// partButton is a card's Turn On / Turn Off.
func (u *ui) partButton(key string, on bool) fyne.CanvasObject {
	if on {
		b := widget.NewButton("Turn Off", func() { u.setParts(map[string]bool{key: false}, nil) })
		b.Importance = widget.LowImportance
		return b
	}
	b := widget.NewButton("Turn On", func() { u.setParts(map[string]bool{key: true}, nil) })
	b.Importance = widget.HighImportance
	return b
}

const webCaddy, webOff = "Caddy", "Off"

// webChoice is what serves ports 80/443 now: Caddy, another web server in
// WSL that runs, or nothing.
func (u *ui) webChoice() string {
	if u.st.Parts.Web {
		return webCaddy
	}
	for _, s := range u.st.OtherWeb {
		if s.Running {
			return s.Label
		}
	}
	return webOff
}

// webPicker picks the web server: SiteMan's Caddy, your own Apache or
// nginx in WSL, or none. SiteMan only starts and stops them (the way
// systemctl does); it never touches their configs or virtual hosts. It is a
// button with a small dialog, not a dropdown: the page redraws every few
// seconds, and a dropdown's popup must not outlive it.
func (u *ui) webPicker() fyne.CanvasObject {
	opts := []string{webCaddy}
	for _, s := range u.st.OtherWeb {
		opts = append(opts, s.Label)
	}
	opts = append(opts, webOff)
	current := u.webChoice()
	return widget.NewButtonWithIcon("Change", theme.MenuDropDownIcon(), func() {
		radio := widget.NewRadioGroup(opts, nil)
		radio.Required = true
		radio.SetSelected(current)
		text := widget.NewLabel("Only one can serve ports 80 and 443. Picking Apache or nginx stops Caddy and starts yours; SiteMan never changes their settings.")
		text.Wrapping = fyne.TextWrapWord
		d := dialog.NewCustomConfirm("Web server", "Use", "Cancel",
			container.NewVBox(text, radio), func(ok bool) {
				if ok && radio.Selected != "" && radio.Selected != current {
					u.pickWeb(radio.Selected)
				}
			}, u.win)
		d.Resize(fyne.NewSize(420, 0))
		d.Show()
	})
}

func (u *ui) pickWeb(pick string) {
	var running []api.WebService
	var chosen *api.WebService
	for i, s := range u.st.OtherWeb {
		if s.Running {
			running = append(running, s)
		}
		if s.Label == pick {
			chosen = &u.st.OtherWeb[i]
		}
	}
	// Stop the other web servers that run, so the one you picked gets the
	// ports (Stop keeps them off after a restart of WSL too; Start undoes it).
	stopOthers := func(keep string) error {
		var cmds []string
		for _, s := range running {
			if s.Name != keep {
				cmds = append(cmds, "systemctl disable --now "+shq(s.Name)+".service")
			}
		}
		if len(cmds) == 0 {
			return nil
		}
		out, err := wslRun(true, strings.Join(cmds, " && "))
		if err != nil {
			return fmt.Errorf("%v: %s", err, strings.TrimSpace(out))
		}
		return nil
	}
	switch {
	case pick == webCaddy:
		go func() {
			if err := stopOthers(""); err != nil {
				fyne.Do(func() { dialog.ShowError(err, u.win) })
			}
			fyne.Do(func() { u.setParts(map[string]bool{"web": true}, nil) })
		}()
	case chosen != nil:
		s := *chosen
		u.setParts(map[string]bool{"web": false}, func() error {
			if err := stopOthers(s.Name); err != nil {
				return err
			}
			out, err := wslRun(true, "systemctl enable --now "+shq(s.Name)+".service")
			if err != nil {
				return fmt.Errorf("%s didn't start: %v: %s", s.Label, err, strings.TrimSpace(out))
			}
			return nil
		})
	default:
		u.setParts(map[string]bool{"web": false}, nil)
	}
}

// allOn reports whether every part is on.
func (u *ui) allOn() bool {
	p := u.st.Parts
	return p.Web && p.DNS && p.PHP && p.Mail
}

// allButton is Home's Start All / Stop All.
func (u *ui) allButton() fyne.CanvasObject {
	all := map[string]bool{}
	if u.allOn() {
		for _, p := range partList {
			all[p.key] = false
		}
		return widget.NewButton("Stop All", func() {
			dialog.ShowConfirm("Stop everything?", "Caddy, .test DNS, PHP and Mailpit stop (and Redis and Elasticsearch when on), freeing their ports (Lando can run). The app keeps showing your sites. Nothing is deleted.", func(ok bool) {
				if ok {
					u.setParts(all, nil)
				}
			}, u.win)
		})
	}
	for _, p := range partList {
		if !p.optional {
			all[p.key] = true
		}
	}
	b := widget.NewButton("Start All", func() {
		if u.webChoice() != webCaddy && u.webChoice() != webOff {
			u.pickWeb(webCaddy)
		}
		u.setParts(all, nil)
	})
	b.Importance = widget.HighImportance
	return b
}

// partTicks are General's "Start when the app opens" ticks.
func (u *ui) partTicks() []fyne.CanvasObject {
	var rows []fyne.CanvasObject
	for _, p := range partList {
		key := p.key
		c := widget.NewCheck("", func(on bool) { u.app.Preferences().SetBool(partKeyPrefix+key, on) })
		c.SetChecked(u.startPart(key))
		rows = append(rows, row(p.label, p.hint, c))
	}
	return rows
}
