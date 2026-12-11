package main

import (
	"fmt"
	"strings"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/layout"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	"siteman/internal/api"
)

func (u *ui) generalPage() fyne.CanvasObject {
	startup := widget.NewCheck("", func(on bool) {
		if err := setStartup(on); err != nil {
			dialog.ShowError(err, u.win)
		}
	})
	startup.SetChecked(startupEnabled())

	daemonState := "Not running"
	if u.stopped {
		daemonState = "Stopped"
	} else if u.connected() {
		daemonState = "Running in WSL · version " + u.st.Version
	} else if u.connErr != "" {
		daemonState = u.connErr
	}
	restart := widget.NewButton("Restart", func() {
		u.runLong("Restarting SiteMan", func() (string, error) {
			return wslRun(true, "systemctl restart siteman.service && echo Restarted.")
		})
	})

	keep := widget.NewCheck("", func(on bool) {
		if on == u.keepRunning() {
			return
		}
		u.app.Preferences().SetBool(keepRunningKey, on)
		go func() {
			verb := map[bool]string{true: "enable", false: "disable"}[on]
			_, _ = wslRun(true, "systemctl "+verb+" siteman.service")
		}()
	})
	keep.SetChecked(u.keepRunning())
	editorSel := widget.NewSelect(editors, func(e string) { u.app.Preferences().SetString(editorKey, e) })
	editorSel.SetSelected(u.editor())
	body := []fyne.CanvasObject{
		section("Startup",
			row("Open SiteMan at sign-in", "", startup),
		),
		section("Start when the app opens", u.partTicks()...),
		muted("SiteMan itself always starts with the app, so you see your sites; it holds no ports. The parts ticked here start with it, the rest wait for Turn On on Home. Closing the app leaves everything as it is."),
		section("When WSL starts",
			row("Start SiteMan with WSL", "On: SiteMan comes back by itself after a restart of WSL or Windows", keep),
		),
		section("Code editor",
			row("Open sites in", "The Code button on a site's page opens its folder here", container.NewGridWrap(fyne.NewSize(180, 38), editorSel)),
		),
		section("SiteMan in WSL",
			container.NewBorder(nil, nil, container.NewHBox(dot(u.connected()), widget.NewLabel(shorten(daemonState, 60))), container.NewHBox(restart, u.onOffButton())),
			muted("Switch the parts on Home; closing the app leaves them as they are. To use Lando, press Stop All on Home, or give SiteMan other ports below."),
		),
	}
	if u.connected() {
		folders := u.st.Settings.ScanFolders
		var rows []fyne.CanvasObject
		for _, f := range folders {
			f := f
			rm := iconButton(theme.ContentRemoveIcon(), "Remove", func() {
				dialog.ShowConfirm("Stop scanning "+f+"?", "Its sites stop being served. Nothing is deleted.", func(ok bool) {
					if ok {
						u.setFolders(without(folders, f))
					}
				}, u.win)
			})
			rows = append(rows, container.NewBorder(nil, nil, widget.NewIcon(theme.FolderIcon()), rm, widget.NewLabel(f)))
		}
		if len(rows) == 0 {
			rows = append(rows, muted("No project folders."))
		}
		addFolder := widget.NewButtonWithIcon("Add folder", theme.ContentAddIcon(), func() {
			entry := widget.NewEntry()
			entry.SetPlaceHolder("/var/www/websites")
			browse := widget.NewButtonWithIcon("", theme.FolderOpenIcon(), func() { u.pickFolder(entry.SetText) })
			dialog.ShowForm("Add a project folder", "Add", "Cancel",
				[]*widget.FormItem{widget.NewFormItem("Folder in WSL", container.NewBorder(nil, nil, nil, browse, entry))},
				func(ok bool) {
					if p := strings.TrimSpace(entry.Text); ok && p != "" {
						u.setFolders(append(append([]string(nil), folders...), p))
					}
				}, u.win)
		})
		rows = append(rows, container.NewHBox(addFolder))
		body = append(body, u.webSettings()...)
		body = append(body,
			section("Project folders", rows...),
			muted(fmt.Sprintf("Every folder inside a project folder is served as <folder>.%s.", u.st.Settings.TLD)),
		)
	}
	return pageLayout("General", "SiteMan runs your sites, PHP and MariaDB in WSL in the background.", nil, body...)
}

func (u *ui) setFolders(folders []string) {
	if folders == nil {
		folders = []string{}
	}
	u.call("POST", "/v1/settings", api.Settings{ScanFolders: folders})
}

func without(list []string, item string) []string {
	out := []string{}
	for _, s := range list {
		if s != item {
			out = append(out, s)
		}
	}
	return out
}

func (u *ui) aboutPage() fyne.CanvasObject {
	daemon := "not running"
	if u.connected() {
		daemon = u.st.Version
	}
	mark := canvas.NewImageFromResource(logo)
	mark.FillMode = canvas.ImageFillContain
	name := widget.NewLabelWithStyle("SiteMan", fyne.TextAlignCenter, fyne.TextStyle{Bold: true})
	tag := widget.NewLabelWithStyle("Local WordPress and PHP sites in WSL, without Lando.", fyne.TextAlignCenter, fyne.TextStyle{})
	versions := container.NewGridWithColumns(2,
		widget.NewLabelWithStyle("App", fyne.TextAlignTrailing, fyne.TextStyle{}), widget.NewLabelWithStyle(api.Version, fyne.TextAlignLeading, fyne.TextStyle{Bold: true}),
		widget.NewLabelWithStyle("Daemon", fyne.TextAlignTrailing, fyne.TextStyle{}), widget.NewLabelWithStyle(daemon, fyne.TextAlignLeading, fyne.TextStyle{Bold: true}),
		widget.NewLabelWithStyle("This start", fyne.TextAlignTrailing, fyne.TextStyle{}), widget.NewLabel(startTimes.String()),
	)
	var slow fyne.CanvasObject = layout.NewSpacer()
	if r := slowStartReport(); r != "" {
		slow = widget.NewButton("Copy Slow Start Report", func() { u.app.Clipboard().SetContent(r) })
	}
	data := widget.NewButton("Data Folder", func() {
		if dir, err := wsl(dataDirScript); err == nil {
			_ = openPath(toWindowsPath(strings.TrimSpace(dir)))
		}
	})
	logs := widget.NewButton("Logs", func() {
		if dir, err := wsl(dataDirScript); err == nil {
			_ = openPath(toWindowsPath(strings.TrimSpace(dir) + "/logs"))
		}
	})
	top := container.NewVBox(
		container.NewCenter(container.NewGridWrap(fyne.NewSize(200, 21), mark)),
		name, tag, container.NewCenter(versions),
		container.NewCenter(container.NewHBox(data, logs)),
		container.NewCenter(slow),
	)
	if b := u.checkUpdatesButton(); b != nil {
		top.Add(container.NewCenter(b))
	}
	return container.NewPadded(container.NewCenter(top))
}

// uninstall removes SiteMan from WSL and Windows after a confirmation.
func (u *ui) uninstall() {
	wipe := widget.NewCheck("Also delete SiteMan's databases and settings in WSL", nil)
	msg := widget.NewLabel("This stops SiteMan, removes its service and files from WSL, the .test names from Windows (one admin prompt) and its HTTPS certificate.\n\nSite folders are never touched. PHP and MariaDB packages installed with apt stay.")
	msg.Wrapping = fyne.TextWrapWord
	quit := func() {
		if u.uninstallMode {
			u.app.Quit() // back to the uninstaller, which removes the program
		}
	}
	d := dialog.NewCustomConfirm("Uninstall SiteMan?", "Uninstall", "Cancel", container.NewVBox(msg, wipe), func(ok bool) {
		if !ok {
			quit()
			return
		}
		u.runLong("Uninstalling SiteMan", func() (string, error) {
			var log strings.Builder
			pem, _ := u.getRaw("/v1/ca") // read before the daemon stops
			name, err := wslUser()
			if err != nil {
				return "", err
			}
			cmd := "siteman uninstall --for " + shq(name)
			if wipe.Checked {
				cmd += " --delete-data"
			}
			out, err := wslRun(true, cmd)
			log.WriteString(out)
			if err != nil {
				return log.String(), err
			}
			if err := uninstallHelper(); err != nil {
				fmt.Fprintf(&log, "\n.test names: %v", err)
			} else {
				log.WriteString("\nRemoved the .test names from Windows.")
			}
			if len(pem) > 0 {
				if err := untrustCA(pem); err != nil {
					fmt.Fprintf(&log, "\nHTTPS certificate: %v", err)
				} else {
					log.WriteString("\nRemoved SiteMan's HTTPS certificate.")
				}
			}
			_ = setStartup(false)
			switch {
			case u.uninstallMode:
				log.WriteString("\n\nSiteMan is removed from WSL. Close this to finish uninstalling.")
			case installed():
				log.WriteString("\n\nSiteMan is removed from WSL. To remove the app too, uninstall SiteMan in Windows Settings > Apps.")
			default:
				log.WriteString("\n\nSiteMan is uninstalled. You can delete this SiteMan folder.")
			}
			return log.String(), nil
		}, quit)
	}, u.win)
	d.Resize(fyne.NewSize(560, 280))
	d.Show()
}
