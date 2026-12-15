package main

import (
	"fmt"
	"image/color"
	"strings"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	"forgesites/internal/api"
)

// branchName is the site's branch for one-line summaries ("" when the folder
// isn't a git repository).
func branchName(g *api.GitStatus) string {
	switch {
	case g == nil || g.Error != "":
		return ""
	case g.Detached:
		return "detached at " + g.Commit
	}
	return g.Branch
}

// gitSummary is "3 changed · 2 to push · 1 to pull", or "no changes".
func gitSummary(g *api.GitStatus) string {
	var parts []string
	if g.Changed > 0 {
		parts = append(parts, fmt.Sprintf("%d changed", g.Changed))
	}
	if g.Ahead > 0 {
		parts = append(parts, fmt.Sprintf("%d to push", g.Ahead))
	}
	if g.Behind > 0 {
		parts = append(parts, fmt.Sprintf("%d to pull", g.Behind))
	}
	if g.Upstream == "" && !g.Detached {
		parts = append(parts, "not on the remote yet")
	}
	if len(parts) == 0 {
		return "no changes, up to date"
	}
	return strings.Join(parts, " · ")
}

// gitRow is the Overview's Git line: branch, changes, Switch and New Branch.
func (u *ui) gitRow(s api.SiteView) fyne.CanvasObject {
	g := s.Git
	if g == nil {
		return nil
	}
	if g.Error != "" {
		return group(row("Git", shorten(g.Error, 90)))
	}
	sw := widget.NewButton("Switch Branch", func() { u.branchDialog(s, false) })
	nb := widget.NewButton("New Branch", func() { u.branchDialog(s, true) })
	detail := gitSummary(g)
	if g.Upstream != "" {
		detail += " (vs " + g.Upstream + ")"
	}
	return group(row("Branch "+branchName(g), detail, sw, nb))
}

// branchItem is one line of the branch picker.
type branchItem struct {
	name, note string
}

// branchItems is local branches, then remote ones, filtered by q. For a
// switch, a remote branch with a local one of the same name is left out (the
// local one stands for it); as a base for a new branch every remote branch is
// shown, since origin/develop may be newer than your develop.
func branchItems(b *api.GitBranches, q string, allRemote bool) []branchItem {
	q = strings.ToLower(strings.TrimSpace(q))
	local := map[string]bool{}
	var out []branchItem
	add := func(name, note string) {
		if q == "" || strings.Contains(strings.ToLower(name), q) {
			out = append(out, branchItem{name, note})
		}
	}
	for _, n := range b.Local {
		local[n] = true
		note := ""
		if n == b.Current {
			note = "current"
		}
		add(n, note)
	}
	for _, r := range b.Remote {
		if _, short, ok := strings.Cut(r, "/"); ok && local[short] && !allRemote {
			continue // the local branch stands for it
		}
		add(r, "remote")
	}
	return out
}

// branchDialog loads the site's branches, then shows Switch Branch, or New
// Branch with a "start from" picker.
func (u *ui) branchDialog(s api.SiteView, create bool) {
	go func() {
		var b api.GitBranches
		err := u.apiDo("GET", "/v1/sites/"+s.Name+"/git/branches", nil, &b)
		fyne.Do(func() {
			if err != nil {
				dialog.ShowError(err, u.win)
				return
			}
			u.showBranchDialog(s, &b, create)
		})
	}()
}

func (u *ui) showBranchDialog(s api.SiteView, b *api.GitBranches, create bool) {
	picked := b.Current
	filter := widget.NewEntry()
	filter.SetPlaceHolder("Filter branches")
	items := branchItems(b, "", create)
	list := widget.NewList(
		func() int { return len(items) },
		func() fyne.CanvasObject {
			return container.NewBorder(nil, nil, nil, note("remote"), widget.NewLabel("branch"))
		},
		func(i widget.ListItemID, o fyne.CanvasObject) {
			c := o.(*fyne.Container)
			c.Objects[0].(*widget.Label).SetText(items[i].name)
			c.Objects[1].(*widget.Label).SetText(items[i].note)
		},
	)
	selectPicked := func() {
		list.UnselectAll()
		for i, it := range items {
			if it.name == picked {
				list.Select(i)
				list.ScrollTo(i)
			}
		}
	}
	list.OnSelected = func(i widget.ListItemID) { picked = items[i].name }
	filter.OnChanged = func(q string) {
		items = branchItems(b, q, create)
		list.Refresh()
		selectPicked()
	}
	selectPicked()

	fetch := widget.NewButtonWithIcon("Fetch", theme.ViewRefreshIcon(), nil)
	fetch.Importance = widget.LowImportance
	fetch.OnTapped = func() {
		fetch.Disable()
		fetch.SetText("Fetching...")
		go func() {
			err := u.apiDo("POST", "/v1/sites/"+s.Name+"/git/fetch", map[string]string{}, nil)
			var nb api.GitBranches
			if err == nil {
				err = u.apiDo("GET", "/v1/sites/"+s.Name+"/git/branches", nil, &nb)
			}
			fyne.Do(func() {
				fetch.Enable()
				fetch.SetText("Fetch")
				if err != nil {
					dialog.ShowError(err, u.win)
					return
				}
				*b = nb
				items = branchItems(b, filter.Text, create)
				list.Refresh()
				selectPicked()
			})
		}()
	}

	size := canvas.NewRectangle(color.Transparent)
	size.SetMinSize(fyne.NewSize(440, 260))
	picker := container.NewBorder(container.NewBorder(nil, nil, nil, fetch, filter), nil, nil, nil, container.NewStack(size, list))

	changes := ""
	if s.Git != nil && s.Git.Changed > 0 {
		changes = fmt.Sprintf(" Your %d uncommitted change%s come along (git refuses if they clash with the other branch).", s.Git.Changed, plural(s.Git.Changed))
	}
	var body *fyne.Container
	var title, ok string
	var run func()
	if create {
		name := widget.NewEntry()
		name.SetPlaceHolder("feature/my-change")
		title, ok = "New branch for "+s.Name, "Create"
		body = container.NewBorder(
			container.NewVBox(widget.NewLabelWithStyle("Name", fyne.TextAlignLeading, fyne.TextStyle{Bold: true}), name,
				widget.NewLabelWithStyle("Start from", fyne.TextAlignLeading, fyne.TextStyle{Bold: true})),
			muted("ForgeSites creates the branch from the one you pick and switches the site to it."+changes+" Commit, pull and push stay in your editor."),
			nil, nil, picker)
		run = func() {
			if v := strings.TrimSpace(name.Text); v != "" {
				u.call("POST", "/v1/sites/"+s.Name+"/git/branch", map[string]string{"name": v, "from": picked})
			}
		}
		defer u.win.Canvas().Focus(name)
	} else {
		title, ok = "Switch branch for "+s.Name, "Switch"
		body = container.NewBorder(nil,
			muted("A remote branch (origin/...) gets a local branch that tracks it."+changes+" Fetch first to see branches pushed by others."),
			nil, nil, picker)
		run = func() {
			if picked != "" && picked != b.Current {
				u.call("POST", "/v1/sites/"+s.Name+"/git/switch", map[string]string{"branch": picked})
			}
		}
	}
	d := dialog.NewCustomConfirm(title, ok, "Cancel", body, func(yes bool) {
		if yes {
			run()
		}
	}, u.win)
	d.Resize(fyne.NewSize(560, 520))
	d.Show()
}
