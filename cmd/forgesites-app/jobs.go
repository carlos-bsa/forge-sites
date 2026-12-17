package main

import (
	"fmt"
	"strings"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/widget"

	"forgesites/internal/api"
)

// Pantheon pulls and pushes run as jobs inside ForgeSites in WSL. The window
// only shows a job's output: closing it (or the app) leaves the job running,
// and opening it again shows everything from the start.

// apiDo sends one request to the daemon.
func (u *ui) apiDo(method, path string, body, out any) error {
	u.mu.Lock()
	c := u.client
	u.mu.Unlock()
	if c == nil {
		return fmt.Errorf("ForgeSites isn't running in WSL")
	}
	return c.Do(method, path, body, out)
}

// siteJob is the site's running job, or else its newest one (nil if none).
func (u *ui) siteJob(site string) *api.Job {
	for i := range u.st.Jobs { // newest first
		if u.st.Jobs[i].Site == site {
			return &u.st.Jobs[i]
		}
	}
	return nil
}

// runningJob is the site's running job, if any.
func (u *ui) runningJob(site string) *api.Job {
	if j := u.siteJob(site); j != nil && j.State == "running" {
		return j
	}
	return nil
}

// startSync starts a pull or push in WSL and shows its window.
func (u *ui) startSync(s api.SiteView, verb, env string, db, files, backup bool) {
	if j := u.runningJob(s.Name); j != nil {
		u.showJob(*j)
		return
	}
	go func() {
		// rsync and ssh are installed as root first when missing.
		if out, err := wslRun(true, "forgesites pantheon prepare >/dev/null"); err != nil {
			fyne.Do(func() { dialog.ShowError(fmt.Errorf("%v: %s", err, strings.TrimSpace(out)), u.win) })
			return
		}
		var job api.Job
		err := u.apiDo("POST", "/v1/sites/"+s.Name+"/pantheon/sync",
			map[string]any{"verb": verb, "env": env, "db": db, "files": files, "backup": backup}, &job)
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

// jobText turns a job's raw output into lines, the way a terminal shows
// progress bars that redraw with \r.
func jobText(raw string) []string {
	lines := strings.Split(strings.TrimRight(raw, "\n"), "\n")
	for i, l := range lines {
		l = strings.TrimRight(l, "\r")
		if k := strings.LastIndex(l, "\r"); k >= 0 {
			l = l[k+1:]
		}
		lines[i] = l
	}
	if len(lines) > 400 {
		lines = lines[len(lines)-400:]
	}
	return lines
}

// jobStep is the last "== step" line of a job's output.
func jobStep(lines []string) string {
	for i := len(lines) - 1; i >= 0; i-- {
		if step, ok := strings.CutPrefix(strings.TrimSpace(lines[i]), "== "); ok {
			return step
		}
	}
	return ""
}

// showJob opens a window on a job and follows it until it ends or the
// window closes.
func (u *ui) showJob(job api.Job) {
	out := widget.NewMultiLineEntry()
	out.TextStyle = fyne.TextStyle{Monospace: true}
	out.Wrapping = fyne.TextWrapBreak
	out.SetMinRowsVisible(14)
	status := widget.NewLabel("Running... this can take a few minutes.")
	bar := widget.NewProgressBarInfinite()
	note := muted("You can close this window: it keeps running in ForgeSites, and the site's Pantheon tab opens it again.")
	d := dialog.NewCustom(job.Title, "Close", container.NewBorder(container.NewVBox(status, bar, note), nil, nil, nil, out), u.win)
	d.Resize(fyne.NewSize(820, 500))
	closed := make(chan struct{})
	d.SetOnClosed(func() { close(closed) })
	d.Show()

	var raw strings.Builder
	var next int64
	show := func(j api.Job) {
		lines := jobText(raw.String())
		out.SetText(strings.Join(lines, "\n"))
		out.CursorRow = len(lines)
		out.Refresh()
		switch j.State {
		case "running":
			if step := jobStep(lines); step != "" {
				status.SetText(step + "...")
			}
			return
		case "done":
			status.SetText("✓ Finished " + ago(j.Ended) + ".")
			status.Importance = widget.SuccessImportance
		default:
			msg := j.Error
			if msg == "" {
				msg = j.State
			}
			status.SetText("✗ Failed: " + msg)
			status.Importance = widget.DangerImportance
		}
		status.TextStyle = fyne.TextStyle{Bold: true}
		status.Refresh()
		bar.Stop()
		bar.Hide()
		note.Hide()
	}
	go func() {
		for {
			var r struct {
				Job  api.Job `json:"job"`
				Log  string  `json:"log"`
				Next int64   `json:"next"`
			}
			err := u.apiDo("GET", fmt.Sprintf("/v1/jobs/%s?from=%d", job.ID, next), nil, &r)
			if err == nil {
				next = r.Next
				fyne.Do(func() {
					raw.WriteString(r.Log)
					show(r.Job)
				})
				if r.Job.State != "running" && r.Log == "" {
					u.refresh()
					return
				}
			}
			select {
			case <-closed:
				return
			case <-time.After(700 * time.Millisecond):
			}
		}
	}()
}

// noteJob remembers a job's state, so watchJobs can tell when it ends.
func (u *ui) noteJob(j api.Job) {
	if u.jobStates == nil {
		u.jobStates = map[string]string{}
	}
	u.jobStates[j.ID] = j.State
}

// watchJobs sends a notification when a job seen running has ended, even
// when its window was closed. Runs on the UI goroutine after each refresh.
func (u *ui) watchJobs() {
	for _, j := range u.st.Jobs {
		before, seen := u.jobStates[j.ID]
		if seen && before == "running" && j.State != "running" {
			msg := j.Title + ": finished"
			if j.State != "done" {
				msg = j.Title + ": failed"
			}
			u.app.SendNotification(fyne.NewNotification("ForgeSites", msg))
		}
		u.noteJob(j)
	}
}

// wpeJobTitle starts the title of a WP Engine pull (internal/daemon/wpengine.go).
const wpeJobTitle = "Pull from WP Engine "

// pantheonJob and wpeJob tell the Hosting tab's jobs apart, so a Pantheon
// push isn't shown under WP Engine (Carlos, 0.22.6).
func pantheonJob(j api.Job) bool {
	return (j.Kind == "pull" || j.Kind == "push") && !strings.HasPrefix(j.Title, wpeJobTitle)
}

func wpeJob(j api.Job) bool { return strings.HasPrefix(j.Title, wpeJobTitle) }

// jobRow is a line about the site's running or last job of a kind (which),
// with a button that opens its window.
func (u *ui) jobRow(site string, which func(api.Job) bool) fyne.CanvasObject {
	var j *api.Job
	for i := range u.st.Jobs { // newest first
		if u.st.Jobs[i].Site == site && which(u.st.Jobs[i]) {
			j = &u.st.Jobs[i]
			break
		}
	}
	if j == nil {
		return nil
	}
	label := "Show Log"
	var what string
	switch j.State {
	case "running":
		what, label = "running, started "+ago(j.Started), "Show Progress"
	case "done":
		what = "✓ finished " + ago(j.Ended)
	default:
		what = "✗ failed " + ago(j.Ended)
	}
	job := *j
	return row(j.Title, what, widget.NewButton(label, func() { u.showJob(job) }))
}
