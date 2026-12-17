package daemon

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"slices"

	"forgesites/internal/api"
	"forgesites/internal/config"
	"forgesites/internal/jobs"
	"forgesites/internal/pantheon"
	"forgesites/internal/web"
)

// WP Engine is pull only: link installs to a site (ForgeSites finds the SSH
// key that gets in), then pull the database and files as a job. Sites can
// also load uploads missing here from the live site (WP Engine or Pantheon).

// fillRemote adds what ForgeSites knows about linked WP Engine installs and
// works out where missing media comes from.
func fillRemote(root string, views []SiteView) {
	for i := range views {
		v := &views[i]
		for j, l := range v.WPEngine {
			if info, ok := pantheon.WPEInstallInfo(root, l.Install); ok {
				v.WPEngine[j].Home, v.WPEngine[j].Key = info.Home, info.Key
			}
		}
		v.MediaOrigin = mediaOrigin(*v)
		if v.MediaProxy && v.MediaOrigin == "" {
			v.Problems = append(v.Problems, "Load media from live is on, but ForgeSites doesn't know the live address: link WP Engine or Pantheon, or type the address")
		}
	}
}

// mediaOrigin is the address missing uploads come from: the one typed,
// else the first linked WP Engine install, else Pantheon's live.
func mediaOrigin(v SiteView) string {
	if v.MediaFrom != "" {
		o, _ := web.MediaOrigin(v.MediaFrom)
		return o
	}
	for _, l := range v.WPEngine {
		if l.Home != "" {
			if o, err := web.MediaOrigin(l.Home); err == nil {
				return o
			}
		}
	}
	if v.Pantheon != "" {
		return "https://live-" + v.Pantheon + ".pantheonsite.io"
	}
	return ""
}

func (d *Daemon) siteView(name string) (SiteView, bool) {
	for _, v := range d.Views() {
		if v.Name == name {
			return v, true
		}
	}
	return SiteView{}, false
}

// handleWPELink links a WP Engine install to a site, finding its key first.
func (d *Daemon) handleWPELink(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Install string `json:"install"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		reply(w, nil, badRequest(err))
		return
	}
	name := r.PathValue("name")
	if _, ok := d.siteView(name); !ok {
		reply(w, nil, notFound(fmt.Errorf("no site called %s", name)))
		return
	}
	if !pantheon.ValidInstall(req.Install) {
		reply(w, nil, badRequest(fmt.Errorf("%q isn't a WP Engine install name (lowercase letters and digits, as in the User Portal)", req.Install)))
		return
	}
	info, err := pantheon.LinkWPE(d.Root, req.Install)
	if err != nil {
		reply(w, nil, badRequest(err))
		return
	}
	err = d.updateSite(name, func(s *config.Site) {
		if !slices.Contains(s.WPEngine, req.Install) {
			s.WPEngine = append(s.WPEngine, req.Install)
		}
	})
	reply(w, wpeLinkReply(req.Install, info), err)
}

func wpeLinkReply(install string, info pantheon.WPEInstall) map[string]string {
	return map[string]string{"install": install, "home": info.Home, "key": info.Key}
}

// handleWPEUnlink removes a linked install from a site.
func (d *Daemon) handleWPEUnlink(w http.ResponseWriter, r *http.Request) {
	install := r.PathValue("install")
	reply(w, nil, d.updateSite(r.PathValue("name"), func(s *config.Site) {
		s.WPEngine = slices.DeleteFunc(s.WPEngine, func(i string) bool { return i == install })
	}))
}

// handleWPEPull starts a pull from a linked WP Engine install.
func (d *Daemon) handleWPEPull(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Install string `json:"install"`
		DB      bool   `json:"db"`
		Uploads bool   `json:"uploads"`
		Code    bool   `json:"code"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		reply(w, nil, badRequest(err))
		return
	}
	job, err := d.startWPEPull(r.PathValue("name"), req.Install, req.DB, req.Uploads, req.Code)
	reply(w, job, err)
}

func (d *Daemon) startWPEPull(site, install string, db, uploads, code bool) (jobs.Job, error) {
	if d.Jobs == nil {
		return jobs.Job{}, errors.New("ForgeSites is still starting; try again in a moment")
	}
	if !pantheon.ValidInstall(install) {
		return jobs.Job{}, badRequest(fmt.Errorf("invalid install %q", install))
	}
	if !db && !uploads && !code {
		return jobs.Job{}, badRequest(errors.New("pick the database, the uploads, or plugins and themes"))
	}
	v, ok := d.siteView(site)
	if !ok {
		return jobs.Job{}, notFound(fmt.Errorf("no site %q", site))
	}
	if !slices.ContainsFunc(v.WPEngine, func(l api.WPEngineLink) bool { return l.Install == install }) {
		return jobs.Job{}, badRequest(fmt.Errorf("%s isn't linked to the WP Engine install %s", site, install))
	}
	exe, err := os.Executable()
	if err != nil {
		return jobs.Job{}, err
	}
	args := []string{"wpengine", "pull", site, "--from", install}
	if db {
		args = append(args, "--db")
	}
	if uploads {
		args = append(args, "--uploads")
	}
	if code {
		args = append(args, "--code")
	}
	cmd := exec.Command(exe, args...)
	cmd.Env = append(os.Environ(), "FORGESITES_HOME="+d.Root)
	// The app tells WP Engine jobs by this title (wpeJobTitle in cmd/forgesites-app/jobs.go).
	job, err := d.Jobs.Start(site, "pull", "Pull from WP Engine "+install, cmd)
	if errors.Is(err, jobs.ErrBusy) {
		return job, httpError{http.StatusConflict, err}
	}
	return job, err
}

// handleMedia turns loading missing media from live on or off, with an
// optional address ("" = automatic).
func (d *Daemon) handleMedia(w http.ResponseWriter, r *http.Request) {
	var req struct {
		On   bool   `json:"on"`
		From string `json:"from"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		reply(w, nil, badRequest(err))
		return
	}
	if req.From != "" {
		o, err := web.MediaOrigin(req.From)
		if err != nil {
			reply(w, nil, badRequest(err))
			return
		}
		req.From = o
	}
	reply(w, nil, d.updateSite(r.PathValue("name"), func(s *config.Site) {
		s.MediaProxy, s.MediaFrom = req.On, req.From
	}))
}
