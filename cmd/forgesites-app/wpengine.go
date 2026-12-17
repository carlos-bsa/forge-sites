package main

import (
	"fmt"
	"net/url"
	"path/filepath"
	"strings"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	"forgesites/internal/api"
)

// WP Engine is pull only: the tab links installs (ForgeSites finds which of
// the user's SSH keys gets in) and pulls from them as jobs. Nothing is ever
// sent to WP Engine.

func (u *ui) siteWPEngine(s api.SiteView) fyne.CanvasObject {
	var rows []fyne.CanvasObject
	busy := u.runningJob(s.Name) != nil
	for _, l := range s.WPEngine {
		l := l
		detail := "Not checked yet"
		if l.Home != "" {
			detail = l.Home + "  ·  key " + filepath.Base(l.Key)
		}
		pull := widget.NewButtonWithIcon("Pull...", theme.DownloadIcon(), func() { u.noteRecent(s.Name); u.wpePullDialog(s, l.Install) })
		pull.Importance = widget.HighImportance
		if busy {
			pull.Disable()
		}
		unlink := widget.NewButton("Unlink", func() {
			u.call("DELETE", "/v1/sites/"+s.Name+"/wpengine/"+l.Install, nil)
		})
		unlink.Importance = widget.LowImportance
		rows = append(rows, row(l.Install, detail, unlink, pull))
	}

	install := widget.NewEntry()
	install.SetPlaceHolder("install name, e.g. acmeprod")
	status := note("")
	status.Hide()
	var link *widget.Button
	link = widget.NewButton("Link", func() {
		name := strings.ToLower(strings.TrimSpace(install.Text))
		if name == "" {
			return
		}
		link.Disable()
		status.SetText("Checking your SSH keys against " + name + "...")
		status.Show()
		go func() {
			err := u.apiDo("POST", "/v1/sites/"+s.Name+"/wpengine", map[string]string{"install": name}, nil)
			fyne.Do(func() {
				link.Enable()
				status.Hide()
				if err != nil {
					dialog.ShowError(err, u.win)
					return
				}
			})
			u.refresh()
		}()
	})
	if len(s.WPEngine) == 0 {
		link.Importance = widget.HighImportance
	}
	rows = append(rows,
		container.NewBorder(nil, nil, widget.NewLabel("Install"), link, install),
		status,
		muted("Type the install's name as the User Portal shows it (production, staging and development are separate installs). ForgeSites tries every SSH key in WSL and remembers the one that gets in."))
	if r := u.jobRow(s.Name, wpeJob); r != nil {
		rows = append(rows, r)
	}

	return container.NewVBox(
		section("WP Engine (pull only)", rows...),
		u.wpeKeys(),
	)
}

// wpeKeys is the SSH keys section: copy your key for the User Portal.
func (u *ui) wpeKeys() fyne.CanvasObject {
	var keyBtn *widget.Button
	keyBtn = widget.NewButtonWithIcon("Copy My SSH Key", theme.ContentCopyIcon(), func() {
		go func() {
			out, err := wslRun(false, "forgesites ssh-key --create")
			fyne.Do(func() {
				if err != nil {
					dialog.ShowError(fmt.Errorf("%s", strings.TrimSpace(out)), u.win)
					return
				}
				u.copyText(keyBtn, strings.TrimSpace(out))
			})
		}()
	})
	keyBtn.Importance = widget.LowImportance
	portal, _ := url.Parse("https://my.wpengine.com/profile/ssh_keys")
	return section("SSH keys",
		row("Your keys", "One key reaches every install your WP Engine login can open. Add it in the User Portal under Profile > SSH keys.", keyBtn),
		widget.NewHyperlink("Open WP Engine SSH keys", portal))
}

// wpenginePage is Hosting > WP Engine: every linked install, by site.
func (u *ui) wpenginePage() fyne.CanvasObject {
	if !u.connected() {
		return u.notConnected("WP Engine")
	}
	var rows []fyne.CanvasObject
	for _, s := range u.sites {
		s := s
		for _, l := range s.WPEngine {
			l := l
			detail := l.Install + ".ssh.wpengine.net"
			if l.Home != "" {
				detail = l.Home
			}
			pull := widget.NewButtonWithIcon("Pull...", theme.DownloadIcon(), func() { u.noteRecent(s.Name); u.wpePullDialog(s, l.Install) })
			pull.Importance = widget.LowImportance
			if u.runningJob(s.Name) != nil {
				pull.Disable()
			}
			show := widget.NewButton("Site", func() { u.selectedSite, u.siteTab = s.Name, "Hosting"; u.goTo("Sites") })
			show.Importance = widget.LowImportance
			rows = append(rows, row(s.Name+"  ←  "+l.Install, detail, show, pull))
		}
	}
	if len(rows) == 0 {
		rows = append(rows, muted("No installs linked yet. Open a site, then its Hosting tab, and type the install's name."))
	}
	return pageLayout("WP Engine", "Pull only: ForgeSites copies the database and files from WP Engine and never sends anything back.", nil,
		section("Linked installs", rows...),
		u.wpeKeys(),
	)
}

// wpePullDialog asks what to pull from an install, then runs it as a job.
func (u *ui) wpePullDialog(s api.SiteView, install string) {
	db := widget.NewCheck("Database (a snapshot is taken first; addresses change to "+strings.TrimPrefix(strings.TrimPrefix(s.URL, "https://"), "http://")+")", nil)
	db.SetChecked(true)
	uploads := widget.NewCheck("Uploads (wp-content/uploads)", nil)
	code := widget.NewCheck("Plugins and themes (overwrites changed files here; git shows them)", nil)
	hint := muted("Tip: leave Uploads off and turn on Media from live on the Overview tab to see images without downloading them.")
	body := container.NewVBox(db, uploads, code, hint)
	dlg := dialog.NewCustomConfirm("Pull from "+install, "Pull", "Cancel", body, func(ok bool) {
		if !ok {
			return
		}
		if !db.Checked && !uploads.Checked && !code.Checked {
			dialog.ShowInformation("Nothing to pull", "Pick the database, the uploads or plugins and themes.", u.win)
			return
		}
		u.startWPEPull(s, install, db.Checked, uploads.Checked, code.Checked)
	}, u.win)
	dlg.Resize(fyne.NewSize(560, body.MinSize().Height+140))
	dlg.Show()
}

func (u *ui) startWPEPull(s api.SiteView, install string, db, uploads, code bool) {
	if j := u.runningJob(s.Name); j != nil {
		u.showJob(*j)
		return
	}
	go func() {
		if out, err := wslRun(true, "forgesites pantheon prepare >/dev/null"); err != nil { // rsync and ssh
			fyne.Do(func() { dialog.ShowError(fmt.Errorf("%v: %s", err, strings.TrimSpace(out)), u.win) })
			return
		}
		var job api.Job
		err := u.apiDo("POST", "/v1/sites/"+s.Name+"/wpengine/pull",
			map[string]any{"install": install, "db": db, "uploads": uploads, "code": code}, &job)
		fyne.Do(func() {
			if err != nil {
				dialog.ShowError(err, u.win)
				return
			}
			u.noteJob(job)
			u.showJob(job)
		})
		u.refresh()
	}()
}

// mediaRow is the Overview's "Media from live" line.
func (u *ui) mediaRow(s api.SiteView) fyne.CanvasObject {
	detail := "Off: images missing here show as broken"
	if s.MediaProxy {
		detail = "Missing uploads load from " + s.MediaOrigin
		if s.MediaOrigin == "" {
			detail = "On, but no live address yet"
		}
	}
	change := widget.NewButton("Change...", func() { u.mediaDialog(s) })
	change.Importance = widget.LowImportance
	return group(row("Media from live", detail, change))
}

func (u *ui) mediaDialog(s api.SiteView) {
	on := widget.NewCheck("Load uploads missing here from the live site", nil)
	on.SetChecked(s.MediaProxy)
	addr := widget.NewEntry()
	addr.SetText(s.MediaFrom)
	auto := "link WP Engine or Pantheon, or type the address"
	if s.MediaFrom == "" && s.MediaOrigin != "" {
		auto = s.MediaOrigin
	}
	addr.SetPlaceHolder("automatic: " + auto)
	body := container.NewVBox(on,
		widget.NewForm(widget.NewFormItem("Live address", addr)),
		muted("Pull only the database and the site still shows its images: a file under wp-content/uploads that isn't on this computer is fetched from live when a page asks for it. Nothing is saved or sent to live. Leave the address empty to use the linked WP Engine install or Pantheon's live."))
	dlg := dialog.NewCustomConfirm("Media from live", "Save", "Cancel", body, func(ok bool) {
		if ok {
			u.call("POST", "/v1/sites/"+s.Name+"/media", map[string]any{"on": on.Checked, "from": strings.TrimSpace(addr.Text)})
		}
	}, u.win)
	dlg.Resize(fyne.NewSize(600, body.MinSize().Height+140))
	dlg.Show()
}
