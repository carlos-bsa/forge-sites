package daemon

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"forgesites/internal/api"
	"forgesites/internal/jobs"
	"forgesites/internal/lando"
	"forgesites/internal/mariadb"
)

// Importing a database into a site (from Lando, another database or a file)
// runs as a job, like a Pantheon pull: `forgesites db import` as a child.

func (d *Daemon) handleImport(w http.ResponseWriter, r *http.Request) {
	var req api.ImportRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		reply(w, nil, badRequest(err))
		return
	}
	job, err := d.startImport(r.PathValue("name"), req)
	reply(w, job, err)
}

func (d *Daemon) startImport(site string, req api.ImportRequest) (jobs.Job, error) {
	if d.Jobs == nil {
		return jobs.Job{}, errors.New("ForgeSites is still starting; try again in a moment")
	}
	if _, err := d.siteDir(site); err != nil {
		return jobs.Job{}, err
	}
	args := []string{"db", "import", site}
	var title string
	switch {
	case req.Lando:
		args, title = append(args, "--lando"), "Import from Lando"
	case req.LocalDB != "":
		args, title = append(args, "--local-db", req.LocalDB), "Import from database "+req.LocalDB
	case req.Server != "":
		if req.DB == "" || req.User == "" {
			return jobs.Job{}, badRequest(errors.New("give the server's user and database"))
		}
		args, title = append(args, "--server", req.Server, "--user", req.User, "--database", req.DB), "Import from "+req.DB+" on "+req.Server
	case req.File != "":
		if !filepath.IsAbs(req.File) {
			return jobs.Job{}, badRequest(errors.New("the file needs a full path"))
		}
		if _, err := os.Stat(req.File); err != nil {
			return jobs.Job{}, badRequest(fmt.Errorf("can't read %s", req.File))
		}
		args, title = append(args, "--file", req.File), "Import "+filepath.Base(req.File)
	default:
		return jobs.Job{}, badRequest(errors.New("pick where the database comes from"))
	}
	exe, err := os.Executable()
	if err != nil {
		return jobs.Job{}, err
	}
	cmd := exec.Command(exe, args...)
	cmd.Env = append(os.Environ(), "FORGESITES_HOME="+d.Root, "FORGESITES_IMPORT_PASSWORD="+req.Password)
	job, err := d.Jobs.Start(site, "import", title, cmd)
	if errors.Is(err, jobs.ErrBusy) {
		return job, httpError{http.StatusConflict, err}
	}
	return job, err
}

// handleSiteLando says whether the site's folder is a Lando app and where its
// database container is.
func (d *Daemon) handleSiteLando(w http.ResponseWriter, r *http.Request) {
	dir, err := d.siteDir(r.PathValue("name"))
	if err != nil {
		reply(w, nil, err)
		return
	}
	info := api.LandoInfo{}
	app := lando.AppDir(dir)
	if app == "" {
		reply(w, info, nil)
		return
	}
	info.Found, info.App = true, lando.AppName(app)
	list, err := lando.Containers()
	if err == nil {
		var c lando.Container
		if c, err = lando.DBContainer(list, dir); err == nil {
			info.Container, info.Running = c.Name, c.Running()
		}
	}
	if err != nil {
		info.Error = err.Error()
	}
	reply(w, info, nil)
}

// handleDatabases lists the databases on this computer's MariaDB (as root,
// through its socket), apart from MariaDB's own.
func (d *Daemon) handleDatabases(w http.ResponseWriter, r *http.Request) {
	bin := mariadb.SystemClient(mariadb.Login{}).Bin
	var out, errb bytes.Buffer
	cmd := exec.Command(bin, "-N", "-e", "SHOW DATABASES")
	cmd.Stdout, cmd.Stderr = &out, &errb
	if err := cmd.Run(); err != nil {
		reply(w, nil, fmt.Errorf("couldn't list the databases: %s", strings.TrimSpace(errb.String())))
		return
	}
	skip := []string{"information_schema", "mysql", "performance_schema", "sys"}
	dbs := []string{}
	for _, n := range strings.Fields(out.String()) {
		if !slices.Contains(skip, n) {
			dbs = append(dbs, n)
		}
	}
	reply(w, dbs, nil)
}

// handlePowerOff stops Lando (every Lando container), like `lando poweroff`.
func (d *Daemon) handlePowerOff(w http.ResponseWriter, r *http.Request) {
	err := lando.PowerOff()
	d.landoMu.Lock()
	d.lando, d.landoAt = nil, time.Time{}
	d.landoMu.Unlock()
	if err == nil {
		go func() { _ = d.Sync() }() // Caddy may get ports 80/443 back
	}
	reply(w, nil, err)
}

// landoApps is the running Lando apps as last seen, asking Docker again in
// the background every 15 seconds (never holding up a status).
func (d *Daemon) landoApps() []string {
	d.landoMu.Lock()
	defer d.landoMu.Unlock()
	if !d.landoBusy && time.Since(d.landoAt) > 15*time.Second && lando.Available() {
		d.landoBusy = true
		go func() {
			list, err := lando.Containers()
			d.landoMu.Lock()
			defer d.landoMu.Unlock()
			d.landoBusy, d.landoAt = false, time.Now()
			if err == nil {
				d.lando = lando.RunningApps(list)
			}
		}()
	}
	return d.lando
}
