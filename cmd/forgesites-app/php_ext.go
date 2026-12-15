package main

import (
	"strings"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/widget"
)

// popular are the extensions shown first: what WordPress and its plugins use most.
var popular = []string{"xdebug", "redis", "imagick", "memcached", "apcu", "igbinary", "bcmath", "gmp",
	"soap", "intl", "zip", "gd", "mbstring", "curl", "xml", "mysql", "sqlite3", "ldap", "yaml", "mongodb", "pcov", "ssh2", "tidy", "xsl"}

// extensionsDialog lists a PHP version's extensions; ticking ones that
// aren't installed and pressing Install adds them with apt and restarts
// that version's PHP.
func (u *ui) extensionsDialog(version string) {
	status := widget.NewLabel("Reading the extensions for PHP " + version + "...")
	list := container.NewVBox()
	filter := widget.NewEntry()
	filter.SetPlaceHolder("Filter, e.g. redis")
	picked := map[string]bool{}
	var install *widget.Button
	var d *dialog.CustomDialog
	install = widget.NewButton("Install Selected", func() {
		var names []string
		for n, on := range picked {
			if on {
				names = append(names, n)
			}
		}
		if len(names) == 0 {
			return
		}
		d.Hide()
		user, err := wslUser()
		if err != nil {
			dialog.ShowError(err, u.win)
			return
		}
		u.runLive("Installing "+strings.Join(names, ", ")+" for PHP "+version, true,
			"forgesites php ext install "+shq(version)+" "+strings.Join(names, " ")+
				" && runuser -l "+shq(user)+" -c "+shq("forgesites php reload "+version))
	})
	install.Importance = widget.HighImportance
	install.Disable()

	var exts [][2]string // name, state
	draw := func() {
		q := strings.ToLower(strings.TrimSpace(filter.Text))
		var rows []fyne.CanvasObject
		add := func(name, state string) {
			if q != "" && !strings.Contains(name, q) {
				return
			}
			c := widget.NewCheck(name, func(on bool) {
				picked[name] = on
				install.Disable()
				for _, v := range picked {
					if v {
						install.Enable()
					}
				}
			})
			if state == "installed" {
				c.SetChecked(true)
				c.Disable()
				c.Text = name + "  (installed)"
			} else if picked[name] {
				c.SetChecked(true)
			}
			rows = append(rows, c)
		}
		state := map[string]string{}
		for _, e := range exts {
			state[e[0]] = e[1]
		}
		for _, n := range popular {
			if s, ok := state[n]; ok {
				add(n, s)
			}
		}
		rows = append(rows, widget.NewSeparator())
		for _, e := range exts {
			if !contains(popular, e[0]) {
				add(e[0], e[1])
			}
		}
		list.Objects = rows
		list.Refresh()
	}
	filter.OnChanged = func(string) { draw() }

	body := container.NewBorder(container.NewVBox(status, filter), nil, nil, nil, container.NewVScroll(list))
	d = dialog.NewCustomWithoutButtons("PHP "+version+" extensions", body, u.win)
	d.SetButtons([]fyne.CanvasObject{widget.NewButton("Close", func() { d.Hide() }), install})
	d.Resize(fyne.NewSize(460, 520))
	d.Show()

	go func() {
		out, err := wsl("forgesites php ext " + shq(version))
		fyne.Do(func() {
			if err != nil {
				status.SetText("Couldn't read the extensions: " + err.Error())
				return
			}
			exts = nil
			for _, l := range strings.Split(strings.TrimSpace(out), "\n") {
				if n, s, ok := strings.Cut(l, "\t"); ok {
					exts = append(exts, [2]string{n, s})
				}
			}
			status.SetText("Tick what to add. Installed ones are already loaded.")
			draw()
		})
	}()
}

func contains(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}
