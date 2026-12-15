package main

import (
	"fmt"
	"strings"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/storage"
	"fyne.io/fyne/v2/widget"

	"forgesites/internal/api"
)

// importDialog replaces a site's database with one from its Lando app,
// another database on this computer or another server, or a dump file.
func (u *ui) importDialog(s api.SiteView) {
	if j := u.runningJob(s.Name); j != nil {
		u.showJob(*j)
		return
	}
	go func() {
		var info api.LandoInfo
		var dbs []string
		_ = u.apiDo("GET", "/v1/sites/"+s.Name+"/lando", nil, &info)
		_ = u.apiDo("GET", "/v1/mariadb/databases", nil, &dbs)
		fyne.Do(func() { u.showImport(s, info, dbs) })
	}()
}

const (
	fromLando  = "This site's Lando app"
	fromLocal  = "Another database on this computer"
	fromServer = "A database on another server"
	fromFile   = "A .sql or .sql.gz file"
)

func (u *ui) showImport(s api.SiteView, info api.LandoInfo, dbs []string) {
	var others []string
	for _, d := range dbs {
		if d != s.DB {
			others = append(others, d)
		}
	}
	opts := []string{fromLando, fromLocal, fromServer, fromFile}

	// Lando
	landoNote := muted("")
	switch {
	case !info.Found:
		landoNote.SetText("This site's folder has no .lando.yml.")
	case info.Error != "":
		landoNote.SetText(info.Error)
	case info.Running:
		landoNote.SetText("Lando app " + info.App + ": its database (" + info.Container + ") is running.")
	default:
		landoNote.SetText("Lando app " + info.App + ": its database is stopped. ForgeSites starts it for the import and stops it again; Lando doesn't need to be running.")
	}
	// Another database here
	localSel := widget.NewSelect(others, nil)
	localSel.PlaceHolder = "Pick a database"
	if len(others) == 0 {
		localSel.PlaceHolder = "No other databases"
		localSel.Disable()
	}
	// Another server
	server := widget.NewEntry()
	server.SetText("127.0.0.1:3306")
	user := widget.NewEntry()
	user.SetPlaceHolder("user")
	pass := widget.NewPasswordEntry()
	pass.SetPlaceHolder("password")
	dbName := widget.NewEntry()
	dbName.SetPlaceHolder("database")
	// File
	file := widget.NewEntry()
	file.SetPlaceHolder("/home/you/backup.sql.gz or C:\\Users\\you\\backup.sql")
	browse := widget.NewButton("Browse...", func() {
		d := dialog.NewFileOpen(func(r fyne.URIReadCloser, err error) {
			if err != nil || r == nil {
				return
			}
			r.Close()
			file.SetText(r.URI().Path())
		}, u.win)
		d.SetFilter(storage.NewExtensionFileFilter([]string{".sql", ".gz"}))
		d.Show()
	})

	panes := map[string]fyne.CanvasObject{
		fromLando:  landoNote,
		fromLocal:  container.NewVBox(localSel, muted("Databases on this computer's MariaDB, for example from an nginx or Apache setup you had before ForgeSites.")),
		fromServer: container.NewVBox(container.NewGridWithColumns(2, server, dbName), container.NewGridWithColumns(2, user, pass)),
		fromFile:   container.NewVBox(container.NewBorder(nil, nil, nil, browse, file), muted("A path in WSL or on Windows. .gz files are unpacked as they import.")),
	}
	detail := container.NewStack()
	pick := widget.NewRadioGroup(opts, func(v string) {
		if p := panes[v]; p != nil {
			detail.Objects = []fyne.CanvasObject{p}
			detail.Refresh()
		}
	})
	pick.Required = true // tapping the chosen one again must not clear it (that crashed 0.12-0.14)
	if info.Found {
		pick.SetSelected(fromLando)
	} else if len(others) > 0 {
		pick.SetSelected(fromLocal)
	} else {
		pick.SetSelected(fromFile)
	}
	warn := muted("This replaces " + s.DB + ". ForgeSites saves a snapshot of it first (site > Snapshots), and for WordPress moves the imported site's address to " + s.Domains[0] + ".")
	body := container.NewVBox(pick, widget.NewSeparator(), detail, widget.NewSeparator(), warn)

	d := dialog.NewCustomConfirm("Import a database into "+s.Name, "Import", "Cancel", body, func(ok bool) {
		if !ok {
			return
		}
		req := api.ImportRequest{}
		switch pick.Selected {
		case fromLando:
			if !info.Found {
				dialog.ShowError(fmt.Errorf("this site's folder has no .lando.yml"), u.win)
				return
			}
			req.Lando = true
		case fromLocal:
			req.LocalDB = localSel.Selected
		case fromServer:
			req.Server, req.User, req.Password, req.DB = strings.TrimSpace(server.Text), strings.TrimSpace(user.Text), pass.Text, strings.TrimSpace(dbName.Text)
		case fromFile:
			req.File = strings.TrimSpace(file.Text)
		}
		u.startImport(s, req)
	}, u.win)
	d.Resize(fyne.NewSize(600, 480))
	d.Show()
}

// startImport converts a Windows file path, prepares wp-cli, and starts the
// import job.
func (u *ui) startImport(s api.SiteView, req api.ImportRequest) {
	go func() {
		fail := func(err error) { fyne.Do(func() { dialog.ShowError(err, u.win) }) }
		if req.File != "" && !strings.HasPrefix(req.File, "/") {
			p, err := toLinuxPath(req.File)
			if err != nil {
				fail(err)
				return
			}
			req.File = p
		}
		// wp-cli (for the address change) is installed as root when missing.
		if out, err := wslRun(true, "forgesites pantheon prepare >/dev/null"); err != nil {
			fail(fmt.Errorf("%v: %s", err, strings.TrimSpace(out)))
			return
		}
		var job api.Job
		if err := u.apiDo("POST", "/v1/sites/"+s.Name+"/import", req, &job); err != nil {
			fail(err)
			return
		}
		fyne.Do(func() {
			u.noteJob(job)
			u.showJob(job)
		})
		u.refresh()
	}()
}
