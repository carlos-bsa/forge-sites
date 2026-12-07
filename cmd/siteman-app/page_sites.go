package main

import (
	"fmt"
	"net/url"
	"path/filepath"
	"slices"
	"sort"
	"strings"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	"siteman/internal/api"
)

func (u *ui) sitesPage() fyne.CanvasObject {
	if !u.connected() {
		return u.notConnected("Sites")
	}
	add := widget.NewButton("Add Site...", u.addSite)
	sites := append([]api.SiteView(nil), u.sites...)
	sort.Slice(sites, func(i, j int) bool { return sites[i].Name < sites[j].Name })
	sub := "Every folder inside your project folders, plus sites you added one by one."
	if len(sites) == 0 {
		return pageLayout("Sites", sub, add, group(muted("No sites yet. Put a project in "+
			strings.Join(u.st.Settings.ScanFolders, ", ")+", or press Add Site.")))
	}

	all := sites
	matches := func(s api.SiteView, q string) bool {
		if q == "" {
			return true
		}
		hay := strings.ToLower(s.Name + " " + strings.Join(s.Domains, " ") + " " + s.Path + " " + s.Pantheon + " " + string(s.Kind) + " " + string(s.Host))
		for _, w := range strings.Fields(strings.ToLower(q)) {
			if !strings.Contains(hay, w) {
				return false
			}
		}
		return true
	}
	filterSites := func() {
		sites = sites[:0:0]
		for _, s := range all {
			if matches(s, u.siteFilter) {
				sites = append(sites, s)
			}
		}
	}
	filterSites()
	sel := 0
	for i, s := range sites {
		if s.Name == u.selectedSite {
			sel = i
		}
	}
	detail := container.NewStack()
	list := widget.NewList(
		func() int { return len(sites) },
		func() fyne.CanvasObject {
			name := widget.NewLabelWithStyle("name", fyne.TextAlignLeading, fyne.TextStyle{Bold: true})
			return container.NewBorder(nil, nil, nil, widget.NewIcon(nil), container.NewVBox(name, note("domain")))
		},
		func(i widget.ListItemID, o fyne.CanvasObject) {
			s := sites[i]
			b := o.(*fyne.Container)
			v := b.Objects[0].(*fyne.Container)
			v.Objects[0].(*widget.Label).SetText(s.Name)
			v.Objects[1].(*widget.Label).SetText(s.Domains[0])
			icon := b.Objects[1].(*widget.Icon)
			switch {
			case len(s.Problems) > 0:
				icon.SetResource(theme.WarningIcon())
			default:
				icon.SetResource(nil)
			}
		},
	)
	list.HideSeparators = true
	list.OnSelected = func(i widget.ListItemID) {
		if u.selectedSite != "" && u.selectedSite != sites[i].Name {
			u.noteRecent(sites[i].Name) // picked by you, not the first one shown
		}
		u.selectedSite = sites[i].Name
		detail.Objects = []fyne.CanvasObject{u.siteDetail(sites[i])}
		detail.Refresh()
	}
	if len(sites) > 0 {
		list.Select(sel)
	}

	// The filter keeps its widget across redraws so typing isn't interrupted.
	if u.siteFilterEntry == nil {
		u.siteFilterEntry = widget.NewEntry()
		u.siteFilterEntry.SetPlaceHolder("Filter sites")
		u.siteFilterEntry.ActionItem = widget.NewButtonWithIcon("", theme.CancelIcon(), func() { u.siteFilterEntry.SetText("") })
	}
	count := note("")
	setCount := func() {
		if u.siteFilter == "" {
			count.SetText(fmt.Sprintf("%d sites", len(all)))
		} else {
			count.SetText(fmt.Sprintf("%d of %d", len(sites), len(all)))
		}
	}
	setCount()
	u.siteFilterEntry.OnChanged = func(q string) {
		u.siteFilter = strings.TrimSpace(q)
		filterSites()
		list.UnselectAll()
		list.Refresh()
		setCount()
		if len(sites) > 0 {
			list.Select(0)
		} else {
			detail.Objects = []fyne.CanvasObject{container.NewCenter(muted("No site matches \"" + u.siteFilter + "\""))}
			detail.Refresh()
		}
	}
	if len(sites) == 0 {
		detail.Objects = []fyne.CanvasObject{container.NewCenter(muted("No site matches \"" + u.siteFilter + "\""))}
	}
	left := container.NewBorder(container.NewBorder(nil, nil, nil, count, u.siteFilterEntry), nil, nil, nil, list)

	split := container.NewHSplit(left, detail)
	split.Offset = 0.3
	head := pageLayout("Sites", sub, add, u.webBanner()...)
	// The split needs the remaining height, so it sits outside the scroll.
	return container.NewPadded(container.NewBorder(stripScroll(head), nil, nil, nil, panel(split)))
}

// stripScroll unwraps pageLayout's scroll so a header can sit above a split.
func stripScroll(o fyne.CanvasObject) fyne.CanvasObject {
	if s, ok := o.(*container.Scroll); ok {
		return s.Content
	}
	return o
}

func (u *ui) siteDetail(s api.SiteView) fyne.CanvasObject {
	link, _ := url.Parse(s.URL)
	title := widget.NewLabelWithStyle(s.Name, fyne.TextAlignLeading, fyne.TextStyle{Bold: true})
	actions := container.NewHBox(
		iconButton(theme.ComputerIcon(), "Open in browser", func() { u.noteRecent(s.Name); _ = openPath(s.URL) }),
		iconButton(theme.FolderOpenIcon(), "Open folder", func() { u.noteRecent(s.Name); _ = openPath(toWindowsPath(s.Path)) }),
		iconButton(theme.MediaPlayIcon(), "Terminal here", func() { u.noteRecent(s.Name); _ = openTerminal(s.Path) }),
	)
	if s.Linked {
		actions.Add(iconButton(theme.ContentRemoveIcon(), "Remove", func() {
			dialog.ShowConfirm("Remove "+s.Name+"?", "SiteMan stops serving it. The folder and its database stay.", func(ok bool) {
				if ok {
					u.selectedSite = ""
					u.call("DELETE", "/v1/sites/"+s.Name, nil)
				}
			}, u.win)
		}))
	}
	head := container.NewVBox(
		container.NewBorder(nil, nil, nil, actions, title),
		widget.NewHyperlink(s.URL, link),
		muted(s.Path),
	)
	kind := string(s.Kind)
	if s.Host != "" {
		kind += " on " + string(s.Host)
	}

	secure := widget.NewCheck("", func(on bool) {
		if on != s.Secure {
			u.call("POST", "/v1/sites/"+s.Name+"/secure", map[string]bool{"secure": on})
		}
	})
	secure.SetChecked(s.Secure)

	auto := "Automatic (" + s.PHP.Version + " from " + s.PHP.Source + ")"
	if s.PHP.Source == "isolated" {
		auto = "Automatic"
	}
	phpSel := widget.NewSelect(append([]string{auto}, u.st.PHP...), nil)
	if s.PHP.Source == "isolated" {
		phpSel.SetSelected(s.PHP.Version)
	} else {
		phpSel.SetSelected(auto)
	}
	phpSel.OnChanged = func(v string) {
		if strings.HasPrefix(v, "Automatic") {
			v = ""
		}
		u.call("POST", "/v1/sites/"+s.Name+"/php", map[string]string{"version": v})
	}

	siteRows := []fyne.CanvasObject{
		kv("Kind", widget.NewLabel(kind)),
		kv("HTTPS", secure),
		kv("Domains", widget.NewLabel(strings.Join(s.Domains, ", ")+"  (and *."+s.Domains[0]+")")),
		kv("PHP", container.NewGridWrap(fyne.NewSize(300, 38), phpSel)),
	}
	if s.Node.Version != "" && s.Node.Source != "default" {
		siteRows = append(siteRows, kv("Node", widget.NewLabel(s.Node.Version+" (from "+s.Node.Source+", nvm use in its folder)")))
	}

	// MariaDB: the shared server unless the site was moved to another version.
	shared := "Shared (MariaDB " + u.st.Settings.MariaDB + ")"
	if u.st.Settings.MariaDB == "" {
		shared = "Shared (none yet)"
	}
	dbOpts := []string{shared}
	for _, v := range u.st.MariaDBInstalled {
		if v != u.st.Settings.MariaDB {
			dbOpts = append(dbOpts, "MariaDB "+v)
		}
	}
	if s.MariaDB.Source == "isolated" && !slices.Contains(dbOpts, "MariaDB "+s.MariaDB.Version) {
		dbOpts = append(dbOpts, "MariaDB "+s.MariaDB.Version)
	}
	dbSel := widget.NewSelect(dbOpts, nil)
	if s.MariaDB.Source == "isolated" {
		dbSel.SetSelected("MariaDB " + s.MariaDB.Version)
	} else {
		dbSel.SetSelected(shared)
	}
	dbSel.OnChanged = func(v string) {
		v = strings.TrimPrefix(v, "MariaDB ")
		if strings.HasPrefix(v, "Shared") {
			v = ""
		}
		u.call("POST", "/v1/sites/"+s.Name+"/mariadb", map[string]string{"version": v})
	}
	password := widget.NewLabel(u.st.DBPassword)
	dbRows := []fyne.CanvasObject{
		kv("Database", widget.NewLabel(s.DB)),
		kv("Server", container.NewGridWrap(fyne.NewSize(300, 38), dbSel)),
		kv("Host", widget.NewLabel(s.DBHost)),
		kv("User", widget.NewLabel(u.st.DBUser)),
		kv("Password", password),
	}
	if s.WantsMariaDB != "" && s.WantsMariaDB != s.MariaDB.Version {
		dbRows = append(dbRows, muted("pantheon.yml asks for MariaDB "+s.WantsMariaDB+". The shared server works for most sites; switch this one above if it doesn't."))
	}

	// The local config file SiteMan writes for WordPress sites.
	var localRows []fyne.CanvasObject
	if c := s.WPConfig; c != nil {
		switch c.State {
		case "written":
			localRows = append(localRows, row(filepath.Base(c.File), "Written by SiteMan, kept out of git"))
		case "theirs":
			take := widget.NewButton("Let SiteMan manage it", func() {
				dialog.ShowConfirm("Replace "+filepath.Base(c.File)+"?",
					"SiteMan keeps your current file as "+filepath.Base(c.File)+".before-siteman and writes its own. Add your own settings below its END line.",
					func(ok bool) {
						if ok {
							u.call("POST", "/v1/sites/"+s.Name+"/wpconfig", map[string]bool{"replace": true})
						}
					}, u.win)
			})
			localRows = append(localRows, row(filepath.Base(c.File), "Yours, not SiteMan's", take))
		default:
			localRows = append(localRows, row("No local file", ""), muted(c.Note))
		}
	}

	body := []fyne.CanvasObject{head}
	if len(s.Problems) > 0 {
		var probs []fyne.CanvasObject
		for _, p := range s.Problems {
			l := widget.NewLabel("! " + p)
			l.Importance = widget.DangerImportance
			l.Wrapping = fyne.TextWrapWord
			probs = append(probs, l)
		}
		body = append(body, group(probs...))
	}
	body = append(body,
		section("Site", siteRows...),
		section("Database", dbRows...),
	)
	if len(localRows) > 0 {
		body = append(body, section("Local config", localRows...))
	}
	if s.Kind != "node" {
		body = append(body, u.logsSection(s), u.snapshotsSection(s))
	}
	if s.Kind == "wordpress" || s.Kind == "php" || s.Host == "pantheon" || s.Pantheon != "" {
		body = append(body, u.pantheonSection(s))
	}
	return container.NewVScroll(container.NewPadded(container.NewVBox(body...)))
}

func iconButton(icon fyne.Resource, _ string, fn func()) *widget.Button {
	b := widget.NewButtonWithIcon("", icon, fn)
	b.Importance = widget.LowImportance
	return b
}

func (u *ui) addSite() {
	path := widget.NewEntry()
	path.SetPlaceHolder("/var/www/websites/my-site")
	name := widget.NewEntry()
	name.SetPlaceHolder("default: the folder name")
	phpSel := widget.NewSelect(append([]string{"From the project"}, u.st.PHP...), nil)
	phpSel.SetSelected("From the project")
	secure := widget.NewCheck("Serve over HTTPS", nil)
	browse := widget.NewButtonWithIcon("", theme.FolderOpenIcon(), func() { u.pickFolder(path.SetText) })
	form := []*widget.FormItem{
		widget.NewFormItem("Folder in WSL", container.NewBorder(nil, nil, nil, browse, path)),
		widget.NewFormItem("Name", name),
		widget.NewFormItem("PHP", phpSel),
		widget.NewFormItem("", secure),
	}
	dlg := dialog.NewForm("Add a site", "Add", "Cancel", form, func(ok bool) {
		if !ok {
			return
		}
		v := phpSel.Selected
		if strings.HasPrefix(v, "From") {
			v = ""
		}
		u.selectedSite = strings.TrimSpace(name.Text)
		u.call("POST", "/v1/sites", api.AddRequest{Path: strings.TrimSpace(path.Text),
			Name: strings.TrimSpace(name.Text), PHP: v, Secure: secure.Checked})
	}, u.win)
	dlg.Resize(fyne.NewSize(560, 300))
	dlg.Show()
}

// pickFolder opens a folder picker and passes the WSL path of the choice.
func (u *ui) pickFolder(set func(string)) {
	d := dialog.NewFolderOpen(func(uri fyne.ListableURI, err error) {
		if err != nil || uri == nil {
			return
		}
		go func() {
			p, err := toLinuxPath(uri.Path())
			fyne.Do(func() {
				if err != nil {
					dialog.ShowError(err, u.win)
					return
				}
				set(p)
			})
		}()
	}, u.win)
	d.Show()
}
