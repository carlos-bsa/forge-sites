package daemon

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"strconv"

	"forgesites/internal/jobs"
	"forgesites/internal/pantheon"
)

// Pantheon pulls and pushes run as jobs in the daemon (forgesites pantheon
// pull/push as a child process), so closing the app's window, or the app,
// doesn't stop them and the app can show their output again later.

// handleSync starts a Pantheon pull or push for a site.
func (d *Daemon) handleSync(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Verb   string `json:"verb"` // "pull" or "push"
		Env    string `json:"env"`
		DB     bool   `json:"db"`
		Files  bool   `json:"files"`
		Backup bool   `json:"backup"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		reply(w, nil, badRequest(err))
		return
	}
	job, err := d.startSync(r.PathValue("name"), req.Verb, req.Env, req.DB, req.Files, req.Backup)
	reply(w, job, err)
}

func (d *Daemon) startSync(site, verb, env string, db, files, backup bool) (jobs.Job, error) {
	if d.Jobs == nil {
		return jobs.Job{}, errors.New("ForgeSites is still starting; try again in a moment")
	}
	if verb != "pull" && verb != "push" {
		return jobs.Job{}, badRequest(fmt.Errorf("verb must be pull or push, not %q", verb))
	}
	if !pantheon.ValidName(env) {
		return jobs.Job{}, badRequest(fmt.Errorf("invalid environment %q", env))
	}
	if verb == "push" && env == "live" {
		return jobs.Job{}, badRequest(errors.New("ForgeSites never pushes to live; push to dev, test or a multidev and deploy from Pantheon"))
	}
	if !db && !files {
		return jobs.Job{}, badRequest(errors.New("pick the database, the files or both"))
	}
	var panSite string
	found := false
	d.mu.Lock()
	for _, v := range d.views {
		if v.Name == site {
			panSite, found = v.Pantheon, true
		}
	}
	d.mu.Unlock()
	if !found {
		return jobs.Job{}, notFound(fmt.Errorf("no site %q", site))
	}
	if panSite == "" {
		return jobs.Job{}, badRequest(fmt.Errorf("%s isn't linked to a Pantheon site", site))
	}
	exe, err := os.Executable()
	if err != nil {
		return jobs.Job{}, err
	}
	args := []string{"pantheon", verb, site, map[string]string{"pull": "--from", "push": "--to"}[verb], env}
	if db {
		args = append(args, "--db")
	}
	if files {
		args = append(args, "--files")
	}
	if !backup {
		args = append(args, "--no-backup")
	}
	title := map[string]string{"pull": "Pull from ", "push": "Push to "}[verb] + panSite + "." + env
	cmd := exec.Command(exe, args...)
	cmd.Env = append(os.Environ(), "FORGESITES_HOME="+d.Root)
	job, err := d.Jobs.Start(site, verb, title, cmd)
	if errors.Is(err, jobs.ErrBusy) {
		return job, httpError{http.StatusConflict, err}
	}
	return job, err
}

// handleJob returns a job and its log from ?from= on.
func (d *Daemon) handleJob(w http.ResponseWriter, r *http.Request) {
	if d.Jobs == nil {
		reply(w, nil, notFound(errors.New("no jobs yet")))
		return
	}
	from, _ := strconv.ParseInt(r.URL.Query().Get("from"), 10, 64)
	job, log, next, err := d.Jobs.Get(r.PathValue("id"), from)
	if err != nil {
		reply(w, nil, notFound(fmt.Errorf("no job %q", r.PathValue("id"))))
		return
	}
	reply(w, map[string]any{"job": job, "log": log, "next": next}, nil)
}
