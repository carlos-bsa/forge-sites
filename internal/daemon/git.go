package daemon

import (
	"encoding/json"
	"fmt"
	"net/http"

	"forgesites/internal/gitstat"
)

// Git state per site: branch, uncommitted changes, ahead/behind. Read-only
// apart from creating a branch; commits, pulls and pushes stay in git.

// fillGit sets Git on each view from the cache (refreshed every few seconds).
func (d *Daemon) fillGit(views []SiteView) {
	dirs := make([]string, len(views))
	for i, v := range views {
		dirs[i] = v.Path
	}
	for i, s := range d.git.Get(dirs) {
		views[i].Git = s
	}
}

// siteDir finds a site's folder by name.
func (d *Daemon) siteDir(name string) (string, error) {
	for _, v := range d.Views() {
		if v.Name == name {
			return v.Path, nil
		}
	}
	return "", notFound(fmt.Errorf("no site %q", name))
}

// gitDo runs a git change on a site's folder, then forgets its cached state.
func (d *Daemon) gitDo(w http.ResponseWriter, r *http.Request, fn func(dir string, req gitReq) error) {
	var req gitReq
	if r.ContentLength != 0 {
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			reply(w, nil, badRequest(err))
			return
		}
	}
	dir, err := d.siteDir(r.PathValue("name"))
	if err != nil {
		reply(w, nil, err)
		return
	}
	err = fn(dir, req)
	d.git.Forget(dir)
	if err != nil {
		err = badRequest(err)
	}
	reply(w, nil, err)
}

type gitReq struct {
	Name   string `json:"name"`   // new branch name
	From   string `json:"from"`   // base for a new branch; "" = current commit
	Branch string `json:"branch"` // branch to switch to
}

func (d *Daemon) handleNewBranch(w http.ResponseWriter, r *http.Request) {
	d.gitDo(w, r, func(dir string, q gitReq) error { return gitstat.NewBranch(dir, q.Name, q.From) })
}

func (d *Daemon) handleSwitchBranch(w http.ResponseWriter, r *http.Request) {
	d.gitDo(w, r, func(dir string, q gitReq) error { return gitstat.Switch(dir, q.Branch) })
}

func (d *Daemon) handleFetch(w http.ResponseWriter, r *http.Request) {
	d.gitDo(w, r, func(dir string, _ gitReq) error { return gitstat.Fetch(dir) })
}

func (d *Daemon) handleBranches(w http.ResponseWriter, r *http.Request) {
	dir, err := d.siteDir(r.PathValue("name"))
	if err != nil {
		reply(w, nil, err)
		return
	}
	b, err := gitstat.Branches(dir)
	if err != nil {
		err = badRequest(err)
	}
	reply(w, b, err)
}
