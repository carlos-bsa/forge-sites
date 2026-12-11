package daemon

import (
	"encoding/json"
	"fmt"
	"net/http"

	"siteman/internal/gitstat"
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

// handleNewBranch creates a branch in a site's folder and switches to it.
func (d *Daemon) handleNewBranch(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Name string `json:"name"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		reply(w, nil, badRequest(err))
		return
	}
	name := r.PathValue("name")
	for _, v := range d.Views() {
		if v.Name == name {
			err := gitstat.NewBranch(v.Path, req.Name)
			d.git.Forget(v.Path)
			if err != nil {
				err = badRequest(err)
			}
			reply(w, nil, err)
			return
		}
	}
	reply(w, nil, notFound(fmt.Errorf("no site %q", name)))
}
