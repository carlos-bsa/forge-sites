// Command siteman-app is SiteMan's Windows control panel. Sites, PHP,
// MariaDB and the web server all run in WSL; this app talks to the daemon's
// local API (WSL forwards 127.0.0.1) and sets up the Windows side.
package main

import (
	"fmt"
	"io"
	"net/http"
	"sort"
	"strings"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/app"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	"siteman/internal/api"
	"siteman/internal/client"
)

type ui struct {
	app    fyne.App
	win    fyne.Window
	client *client.Client

	status *widget.Label
	list   *fyne.Container
	filter *widget.Entry
	sites  []api.SiteView
	st     api.Status

	offeredSetup bool
}

func main() {
	a := app.NewWithID("agency.blacksmith.siteman")
	w := a.NewWindow("SiteMan")
	u := &ui{app: a, win: w, status: widget.NewLabel("Connecting to WSL..."), list: container.NewVBox()}
	u.filter = widget.NewEntry()
	u.filter.SetPlaceHolder("Filter sites")
	u.filter.OnChanged = func(string) { u.render() }

	toolbar := widget.NewToolbar(
		widget.NewToolbarAction(theme.ContentAddIcon(), u.addSite),
		widget.NewToolbarAction(theme.ViewRefreshIcon(), func() { go u.refresh() }),
		widget.NewToolbarSeparator(),
		widget.NewToolbarAction(theme.SettingsIcon(), u.showSetup),
	)
	top := container.NewBorder(nil, nil, toolbar, nil, u.filter)
	w.SetContent(container.NewBorder(top, u.status, nil, nil, container.NewVScroll(u.list)))
	w.Resize(fyne.NewSize(960, 640))

	go func() {
		u.refresh()
		for range time.Tick(15 * time.Second) {
			u.refresh()
		}
	}()
	w.ShowAndRun()
}

// refresh reloads status and sites from the daemon. Safe from any goroutine.
func (u *ui) refresh() {
	if u.client == nil {
		base, token, err := connection()
		if err != nil {
			fyne.Do(func() {
				u.status.SetText(err.Error() + " · open Setup (gear) to set up this computer")
				if !u.offeredSetup {
					u.offeredSetup = true
					u.showFirstRun()
				}
			})
			return
		}
		u.client = client.New(base, token)
	}
	var st api.Status
	var sites []api.SiteView
	err := u.client.Do("GET", "/v1/status", nil, &st)
	if err == nil {
		err = u.client.Do("GET", "/v1/sites", nil, &sites)
	}
	if err != nil {
		u.client = nil // the token may have changed; reconnect next time
		fyne.Do(func() { u.status.SetText("SiteMan isn't answering in WSL: " + err.Error()) })
		return
	}
	var names []string
	for _, s := range sites {
		names = append(names, s.Domains...)
	}
	writeSitesFile(names)
	fyne.Do(func() {
		u.st, u.sites = st, sites
		u.status.SetText(statusLine(st))
		u.render()
	})
}

func statusLine(st api.Status) string {
	db := "MariaDB " + st.MariaDB.Version
	switch {
	case st.MariaDB.Error != "":
		db += ": " + st.MariaDB.Error
	case st.MariaDB.Ready:
		db += fmt.Sprintf(" ready on port %d", st.MariaDB.Port)
	default:
		db += " starting"
	}
	line := fmt.Sprintf("%d sites · PHP %s · %s", st.Sites, strings.Join(st.PHP, ", "), db)
	if st.LastErr != "" {
		line += " · " + st.LastErr
	}
	return line
}

// render rebuilds the site rows from u.sites.
func (u *ui) render() {
	q := strings.ToLower(strings.TrimSpace(u.filter.Text))
	sort.Slice(u.sites, func(i, j int) bool { return u.sites[i].Name < u.sites[j].Name })
	u.list.RemoveAll()
	for _, s := range u.sites {
		if q != "" && !strings.Contains(strings.ToLower(s.Name+" "+s.Path), q) {
			continue
		}
		u.list.Add(u.row(s))
	}
	if len(u.list.Objects) == 0 {
		u.list.Add(widget.NewLabel("No sites. Put a project in /var/www/websites, or press + to add a folder."))
	}
	u.list.Refresh()
}

func (u *ui) row(s api.SiteView) fyne.CanvasObject {
	title := widget.NewLabelWithStyle(s.Name, fyne.TextAlignLeading, fyne.TextStyle{Bold: true})
	host := string(s.Kind)
	if s.Host != "" {
		host += " · " + string(s.Host)
	}
	info := widget.NewLabel(fmt.Sprintf("%s · %s · db %s · %s", s.URL, host, s.DB, s.Path))

	auto := "Auto (" + s.PHP.Version + ")"
	if s.PHP.Source == "isolated" {
		auto = "Auto"
	}
	phpOpts := append([]string{auto}, u.st.PHP...)
	php := widget.NewSelect(phpOpts, nil)
	if s.PHP.Source == "isolated" {
		php.SetSelected(s.PHP.Version)
	} else {
		php.SetSelected(phpOpts[0])
	}
	php.OnChanged = func(v string) {
		if strings.HasPrefix(v, "Auto") {
			v = ""
		}
		u.call("POST", "/v1/sites/"+s.Name+"/php", map[string]string{"version": v})
	}

	secure := widget.NewCheck("HTTPS", func(on bool) {
		if on != s.Secure {
			u.call("POST", "/v1/sites/"+s.Name+"/secure", map[string]bool{"secure": on})
		}
	})
	secure.SetChecked(s.Secure)

	open := widget.NewButtonWithIcon("Open", theme.ComputerIcon(), func() { _ = openPath(s.URL) })
	folder := widget.NewButtonWithIcon("", theme.FolderOpenIcon(), func() { _ = openPath(toWindowsPath(s.Path)) })
	actions := container.NewHBox(widget.NewLabel("PHP"), php, secure, open, folder)
	if s.Linked {
		actions.Add(widget.NewButtonWithIcon("", theme.DeleteIcon(), func() {
			dialog.ShowConfirm("Remove "+s.Name+"?", "SiteMan stops serving it. The folder and database stay.", func(ok bool) {
				if ok {
					u.call("DELETE", "/v1/sites/"+s.Name, nil)
				}
			}, u.win)
		}))
	}

	body := container.NewVBox(container.NewBorder(nil, nil, title, actions), info)
	for _, p := range s.Problems {
		t := widget.NewLabel("! " + p)
		t.Importance = widget.DangerImportance
		body.Add(t)
	}
	return widget.NewCard("", "", body)
}

// call sends a change and refreshes, showing errors in a dialog.
func (u *ui) call(method, path string, body any) {
	go func() {
		if u.client == nil {
			return
		}
		if err := u.client.Do(method, path, body, nil); err != nil {
			fyne.Do(func() { dialog.ShowError(err, u.win) })
		}
		u.refresh()
	}()
}

func (u *ui) addSite() {
	path := widget.NewEntry()
	path.SetPlaceHolder("/var/www/websites/my-site")
	name := widget.NewEntry()
	name.SetPlaceHolder("default: the folder name")
	php := widget.NewSelect(append([]string{"From the project"}, u.st.PHP...), nil)
	php.SetSelected("From the project")
	secure := widget.NewCheck("Serve over HTTPS", nil)
	browse := widget.NewButtonWithIcon("", theme.FolderOpenIcon(), func() {
		d := dialog.NewFolderOpen(func(uri fyne.ListableURI, err error) {
			if err != nil || uri == nil {
				return
			}
			go func() {
				p, err := toLinuxPath(uri.Path())
				fyne.Do(func() {
					if err != nil {
						dialog.ShowError(err, u.win)
						return
					}
					path.SetText(p)
				})
			}()
		}, u.win)
		d.Show()
	})
	form := []*widget.FormItem{
		widget.NewFormItem("Folder in WSL", container.NewBorder(nil, nil, nil, browse, path)),
		widget.NewFormItem("Name", name),
		widget.NewFormItem("PHP", php),
		widget.NewFormItem("", secure),
	}
	dlg := dialog.NewForm("Add a site", "Add", "Cancel", form, func(ok bool) {
		if !ok {
			return
		}
		v := php.Selected
		if strings.HasPrefix(v, "From") {
			v = ""
		}
		u.call("POST", "/v1/sites", api.AddRequest{Path: strings.TrimSpace(path.Text),
			Name: strings.TrimSpace(name.Text), PHP: v, Secure: secure.Checked})
	}, u.win)
	dlg.Resize(fyne.NewSize(560, 300))
	dlg.Show()
}

func (u *ui) showSetup() {
	out := widget.NewMultiLineEntry()
	out.TextStyle = fyne.TextStyle{Monospace: true}
	out.SetMinRowsVisible(12)
	run := func(label string, fn func() (string, error)) *widget.Button {
		return widget.NewButton(label, func() {
			out.SetText(label + "...")
			go func() {
				text, err := fn()
				if err != nil {
					text = strings.TrimSpace(text + "\n" + err.Error())
				}
				fyne.Do(func() { out.SetText(text) })
			}()
		})
	}
	full := widget.NewButton("Set up this computer (WSL, PHP, MariaDB, .test, HTTPS)", u.showFirstRun)
	full.Importance = widget.HighImportance
	helper := run("Set up .test names only (asks for admin once)", func() (string, error) {
		return "Done: .test names now open your SiteMan sites.", installHelper()
	})
	ca := run("Trust SiteMan's HTTPS certificate", func() (string, error) {
		if u.client == nil {
			return "", fmt.Errorf("SiteMan isn't running in WSL")
		}
		pem, err := u.getRaw("/v1/ca")
		if err != nil {
			return "", err
		}
		return "Done: browsers trust https://*.test after a restart. Firefox: turn on security.enterprise_roots.enabled.", trustCA(pem)
	})
	doctor := run("Check everything (siteman doctor)", func() (string, error) { return sitemanCmd("doctor") })
	content := container.NewBorder(container.NewVBox(full, helper, ca, doctor), nil, nil, nil, out)
	d := dialog.NewCustom("Setup", "Close", content, u.win)
	d.Resize(fyne.NewSize(720, 480))
	d.Show()
}

func (u *ui) getRaw(path string) ([]byte, error) {
	req, err := http.NewRequest("GET", u.client.Base+path, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+u.client.Token)
	resp, err := u.client.HTTP.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("%s: %s", resp.Status, strings.TrimSpace(string(data)))
	}
	return data, err
}
