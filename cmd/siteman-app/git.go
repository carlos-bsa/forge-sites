package main

import (
	"fmt"
	"strings"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/widget"

	"siteman/internal/api"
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

// gitRow is the Overview's Git line: branch, changes, and New Branch.
func (u *ui) gitRow(s api.SiteView) fyne.CanvasObject {
	g := s.Git
	if g == nil {
		return nil
	}
	if g.Error != "" {
		return group(row("Git", shorten(g.Error, 90)))
	}
	nb := widget.NewButton("New Branch", func() { u.newBranch(s) })
	title := "Branch " + branchName(g)
	detail := gitSummary(g)
	if g.Upstream != "" {
		detail += " (vs " + g.Upstream + ")"
	}
	return group(row(title, detail, nb))
}

// newBranch asks for a name, then creates the branch and switches to it.
func (u *ui) newBranch(s api.SiteView) {
	name := widget.NewEntry()
	name.SetPlaceHolder("feature/my-change")
	from := "the current commit"
	if b := branchName(s.Git); b != "" {
		from = b
	}
	keep := "."
	if s.Git != nil && s.Git.Changed > 0 {
		keep = fmt.Sprintf(", and your %d uncommitted change%s come along.", s.Git.Changed, plural(s.Git.Changed))
	}
	body := container.NewVBox(
		name,
		muted("Starts from "+from+" and switches the site to it"+keep+" Commit, pull and push stay in your editor."),
	)
	d := dialog.NewCustomConfirm("New branch for "+s.Name, "Create", "Cancel", body, func(ok bool) {
		if v := strings.TrimSpace(name.Text); ok && v != "" {
			u.call("POST", "/v1/sites/"+s.Name+"/git/branch", map[string]string{"name": v})
		}
	}, u.win)
	d.Resize(fyne.NewSize(480, 220))
	d.Show()
	u.win.Canvas().Focus(name)
}
