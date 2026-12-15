package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	"forgesites/internal/api"
)

// logsSection is the Logs part of a site's details.
func (u *ui) logsSection(s api.SiteView) fyne.CanvasObject {
	view := widget.NewButtonWithIcon("View Logs", theme.DocumentIcon(), func() { u.logWindow(s.Name) })
	view.Importance = widget.HighImportance
	rows := []fyne.CanvasObject{row("PHP errors and requests", "Live, for this site only", view)}
	if s.Kind == "wordpress" {
		debug := widget.NewCheck("", func(on bool) {
			if on != s.Debug {
				u.call("POST", "/v1/sites/"+s.Name+"/debug", map[string]bool{"on": on})
			}
		})
		debug.SetChecked(s.Debug)
		rows = append(rows, kv("WordPress debug mode", debug),
			muted("Turns on WP_DEBUG in the local config file: notices, warnings and deprecations go to this log, not the page. wp-config.php isn't touched."))
	}
	return section("Logs", rows...)
}

// logWindow follows a site's PHP error log or request log in its own window.
func (u *ui) logWindow(site string) {
	w := u.app.NewWindow(site + " logs")
	kind := "php"
	out := widget.NewMultiLineEntry()
	out.TextStyle = fyne.TextStyle{Monospace: true}
	out.Wrapping = fyne.TextWrapBreak
	filter := widget.NewEntry()
	filter.SetPlaceHolder("Filter")
	status := note("")
	var last []string
	show := func() {
		f := strings.ToLower(strings.TrimSpace(filter.Text))
		var keep []string
		for _, l := range last {
			if f == "" || strings.Contains(strings.ToLower(l), f) {
				keep = append(keep, l)
			}
		}
		text := strings.Join(keep, "\n")
		if text == "" {
			text = map[string]string{"php": "No PHP errors logged for " + site + ".", "requests": "No requests yet."}[kind]
		}
		if out.Text != text {
			out.SetText(text)
			out.CursorRow = len(keep)
			out.CursorColumn = 0
			out.Refresh()
		}
	}
	load := func() {
		data, err := u.getRaw("/v1/sites/" + site + "/logs?lines=600&kind=" + kind)
		var res struct {
			Lines []string `json:"lines"`
			Size  int64    `json:"size"`
		}
		if err == nil {
			err = json.Unmarshal(data, &res)
		}
		fyne.Do(func() {
			if err != nil {
				status.SetText(err.Error())
				return
			}
			last = res.Lines
			status.SetText(fmt.Sprintf("%d lines, updated %s", len(res.Lines), time.Now().Format("15:04:05")))
			show()
		})
	}
	filter.OnChanged = func(string) { show() }
	tabs := widget.NewRadioGroup([]string{"PHP errors", "Requests"}, func(v string) {
		kind = map[string]string{"PHP errors": "php", "Requests": "requests"}[v]
		last = nil
		go load()
	})
	tabs.Horizontal = true
	tabs.Required = true
	tabs.SetSelected("PHP errors")
	follow := widget.NewCheck("Follow", nil)
	follow.SetChecked(true)
	clear := widget.NewButtonWithIcon("Clear", theme.DeleteIcon(), func() {
		go func() {
			u.mu.Lock()
			c := u.client
			u.mu.Unlock()
			if c != nil {
				_ = c.Do("POST", "/v1/sites/"+site+"/logs/clear?kind="+kind, nil, nil)
			}
			load()
		}()
	})
	copyBtn := widget.NewButtonWithIcon("Copy", theme.ContentCopyIcon(), func() { u.app.Clipboard().SetContent(out.Text) })
	top := container.NewBorder(nil, nil, tabs, container.NewHBox(follow, copyBtn, clear), filter)
	w.SetContent(container.NewBorder(top, status, nil, nil, out))
	w.Resize(fyne.NewSize(900, 520))
	stop := make(chan struct{})
	w.SetOnClosed(func() { close(stop) })
	go func() {
		t := time.NewTicker(2 * time.Second)
		defer t.Stop()
		for {
			select {
			case <-stop:
				return
			case <-t.C:
				if follow.Checked {
					load()
				}
			}
		}
	}()
	w.Show()
}

// snapState caches each site's snapshot list.
type snapState struct {
	list    map[string][]snapView
	loading map[string]bool
	err     map[string]string
}

type snapView struct {
	File  string    `json:"file"`
	Label string    `json:"label"`
	Auto  bool      `json:"auto"`
	Time  time.Time `json:"time"`
	Size  int64     `json:"size"`
}

func (u *ui) loadSnapshots(site string) {
	if u.snaps.loading == nil {
		u.snaps = snapState{list: map[string][]snapView{}, loading: map[string]bool{}, err: map[string]string{}}
	}
	if u.snaps.loading[site] {
		return
	}
	u.snaps.loading[site] = true
	go func() {
		out, err := wslRun(false, "forgesites snapshot list "+shq(site)+" --json")
		var list []snapView
		if err == nil {
			err = json.Unmarshal([]byte(out), &list)
		} else {
			err = errors.New(strings.TrimSpace(out))
		}
		fyne.Do(func() {
			u.snaps.loading[site] = false
			if err != nil {
				u.snaps.err[site] = err.Error()
			} else {
				delete(u.snaps.err, site)
				if list == nil {
					list = []snapView{}
				}
				u.snaps.list[site] = list
			}
			u.redraw()
		})
	}()
}

func (u *ui) afterSnapshot(site string) func() {
	return func() {
		delete(u.snaps.list, site)
		u.loadSnapshots(site)
	}
}

// snapshotsSection is the Database snapshots part of a site's details.
func (u *ui) snapshotsSection(s api.SiteView) fyne.CanvasObject {
	take := widget.NewButtonWithIcon("Take Snapshot", theme.ContentAddIcon(), func() {
		label := widget.NewEntry()
		label.SetPlaceHolder("Optional name, e.g. before-plugin-update")
		dialog.ShowCustomConfirm("Snapshot of "+s.DB, "Save", "Cancel", label, func(ok bool) {
			if ok {
				u.runLong("Saving a snapshot of "+s.DB, func() (string, error) {
					out, err := wslRun(false, "forgesites snapshot take "+shq(s.Name)+" "+shq(strings.TrimSpace(label.Text)))
					fyne.Do(u.afterSnapshot(s.Name))
					return out, err
				})
			}
		}, u.win)
	})
	if u.snaps.list == nil || (u.snaps.list[s.Name] == nil && u.snaps.err[s.Name] == "") {
		u.loadSnapshots(s.Name)
		return section("Database snapshots", row("Loading snapshots...", "", take))
	}
	rows := []fyne.CanvasObject{row("Save the database now, restore it later", "ForgeSites also saves one before every Pantheon pull", take)}
	if e := u.snaps.err[s.Name]; e != "" {
		rows = append(rows, danger(e))
	}
	for _, sn := range u.snaps.list[s.Name] {
		sn := sn
		name := sn.Time.Format("Jan 2, 3:04 PM")
		detail := fmt.Sprintf("%s, %s", sizeText(sn.Size), map[bool]string{true: "automatic", false: "yours"}[sn.Auto])
		if sn.Label != "" {
			name += "  " + sn.Label
		}
		restore := widget.NewButton("Restore", func() {
			dialog.ShowConfirm("Restore this snapshot?", "Replaces "+s.DB+" with the snapshot from "+sn.Time.Format("Jan 2, 3:04 PM")+". Take a snapshot first if you want to keep what's there now.", func(ok bool) {
				if ok {
					u.runLong("Restoring "+s.DB, func() (string, error) {
						return wslRun(false, "forgesites snapshot restore "+shq(s.Name)+" "+shq(sn.File))
					})
				}
			}, u.win)
		})
		restore.Importance = widget.LowImportance
		del := widget.NewButtonWithIcon("", theme.DeleteIcon(), func() {
			dialog.ShowConfirm("Delete this snapshot?", sn.File, func(ok bool) {
				if ok {
					go func() {
						_, _ = wslRun(false, "forgesites snapshot delete "+shq(s.Name)+" "+shq(sn.File))
						fyne.Do(u.afterSnapshot(s.Name))
					}()
				}
			}, u.win)
		})
		del.Importance = widget.LowImportance
		rows = append(rows, row(name, detail, restore, del))
	}
	return section("Database snapshots", rows...)
}

func sizeText(n int64) string {
	switch {
	case n >= 1<<20:
		return fmt.Sprintf("%.1f MB", float64(n)/(1<<20))
	case n >= 1<<10:
		return fmt.Sprintf("%d KB", n>>10)
	}
	return fmt.Sprintf("%d bytes", n)
}
