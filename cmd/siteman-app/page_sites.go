package main

import (
	"fmt"
	"net/url"
	"path/filepath"
	"slices"
	"sort"
	"strings"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	"siteman/internal/api"
	"siteman/internal/siteenv"
)

func (u *ui) sitesPage() fyne.CanvasObject {
	if !u.connected() {
		return u.notConnected("Sites")
	}
	add := widget.NewButtonWithIcon("Add Site", theme.ContentAddIcon(), u.addSite)
	add.Importance = widget.HighImportance
	sites := append([]api.SiteView(nil), u.sites...)
	sort.Slice(sites, func(i, j int) bool { return sites[i].Name < sites[j].Name })
	if len(sites) == 0 {
		return pageLayout("Sites", "Every folder inside your project folders, plus sites you added one by one.", add,
			group(muted("No sites yet. Put a project in "+strings.Join(u.st.Settings.ScanFolders, ", ")+", or press Add Site.")))
	}

	all := sites
	matches := func(s api.SiteView, q string) bool {
		if q == "" {
			return true
		}
		hay := strings.ToLower(s.Name + " " + strings.Join(s.Domains, " ") + " " + s.Path + " " + s.Pantheon + " " + string(s.Kind) + " " + string(s.Host) + " php " + s.PHP.Version)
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
			name.Truncation = fyne.TextTruncateEllipsis
			sub := note("domain")
			sub.Truncation = fyne.TextTruncateEllipsis
			tags := container.NewHBox()
			return container.NewBorder(nil, nil, nil, container.NewCenter(tags), container.NewVBox(name, sub))
		},
		func(i widget.ListItemID, o fyne.CanvasObject) {
			s := sites[i]
			b := o.(*fyne.Container)
			v := b.Objects[0].(*fyne.Container)
			v.Objects[0].(*widget.Label).SetText(s.Name)
			v.Objects[1].(*widget.Label).SetText(s.Domains[0] + " · PHP " + s.PHP.Version)
			tags := b.Objects[1].(*fyne.Container).Objects[0].(*fyne.Container)
			tags.Objects = nil
			if s.RecentErrors > 0 || len(s.Problems) > 0 {
				tags.Add(redDot())
			}
			tags.Refresh()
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
		list.ScrollTo(sel)
	}

	// The filter keeps its widget across redraws so typing isn't interrupted.
	if u.siteFilterEntry == nil {
		u.siteFilterEntry = widget.NewEntry()
		u.siteFilterEntry.ActionItem = widget.NewButtonWithIcon("", theme.CancelIcon(), func() { u.siteFilterEntry.SetText("") })
	}
	setCount := func() {
		if u.siteFilter == "" {
			u.siteFilterEntry.SetPlaceHolder(fmt.Sprintf("Filter %d sites", len(all)))
		}
	}
	setCount()
	noMatch := func() fyne.CanvasObject {
		return container.NewCenter(muted("No site matches \"" + u.siteFilter + "\""))
	}
	u.siteFilterEntry.OnChanged = func(q string) {
		u.siteFilter = strings.TrimSpace(q)
		filterSites()
		list.UnselectAll()
		list.Refresh()
		setCount()
		if len(sites) > 0 {
			list.Select(0)
		} else {
			detail.Objects = []fyne.CanvasObject{noMatch()}
			detail.Refresh()
		}
	}
	if len(sites) == 0 {
		detail.Objects = []fyne.CanvasObject{noMatch()}
	}
	left := container.NewBorder(u.siteFilterEntry, add, nil, nil, list)
	body := container.New(fixedLeft{250}, left, detail)
	if banner := u.webBanner(); len(banner) > 0 {
		return container.NewPadded(container.NewBorder(container.NewVBox(banner...), nil, nil, nil, body))
	}
	return container.NewPadded(body)
}

// fixedLeft gives the first object a fixed width and the second the rest.
type fixedLeft struct{ width float32 }

func (l fixedLeft) Layout(objs []fyne.CanvasObject, size fyne.Size) {
	gap := theme.Padding() * 3
	objs[0].Move(fyne.NewPos(0, 0))
	objs[0].Resize(fyne.NewSize(l.width, size.Height))
	objs[1].Move(fyne.NewPos(l.width+gap, 0))
	objs[1].Resize(fyne.NewSize(size.Width-l.width-gap, size.Height))
}

func (l fixedLeft) MinSize(objs []fyne.CanvasObject) fyne.Size {
	r := objs[1].MinSize()
	return fyne.NewSize(l.width+theme.Padding()*3+r.Width, max(objs[0].MinSize().Height, r.Height))
}

// redDot marks a site with PHP errors or a problem.
func redDot() fyne.CanvasObject {
	c := canvas.NewCircle(colBad)
	return container.NewCenter(container.NewGridWrap(fyne.NewSize(9, 9), c))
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

	// Header: the name, its tags, address and folder, and quick actions.
	name := canvas.NewText(s.Name, theme.Color(theme.ColorNameForeground))
	name.TextSize = 20
	name.TextStyle = fyne.TextStyle{Bold: true}
	tags := container.NewHBox(name)
	if s.Pantheon != "" {
		tags.Add(container.NewCenter(badge("PANTHEON", colAccent)))
	}
	kind := strings.ToUpper(string(s.Kind))
	if kind != "" {
		tags.Add(container.NewCenter(badge(kind, colMuted)))
	}
	openSite := widget.NewButton("Open Site", func() { u.noteRecent(s.Name); _ = openPath(s.URL) })
	openSite.Importance = widget.HighImportance
	top := container.NewHBox(openSite)
	if s.Kind == "wordpress" {
		top.Add(widget.NewButton("WP Admin", func() { u.noteRecent(s.Name); _ = openPath(strings.TrimSuffix(s.URL, "/") + "/wp-admin/") }))
	}
	if !u.served() {
		for _, o := range top.Objects {
			o.(*widget.Button).Disable()
		}
	}
	path := note(s.Path)
	path.Truncation = fyne.TextTruncateEllipsis
	titleBlock := container.NewVBox(tags, widget.NewHyperlink(s.URL, link), path)

	quick := container.NewHBox(
		smallButton("Folder", theme.FolderOpenIcon(), func() { u.noteRecent(s.Name); _ = openPath(toWindowsPath(s.Path)) }),
		smallButton("Terminal", theme.MediaPlayIcon(), func() { u.noteRecent(s.Name); _ = openTerminal(s.Path) }),
		smallButton("Code", codeIcon, func() { u.noteRecent(s.Name); u.openCode(s.Path) }),
	)
	if s.Pantheon != "" {
		quick.Add(smallButton("Pull", theme.DownloadIcon(), func() { u.noteRecent(s.Name); u.syncPick(s, "pull") }))
		quick.Add(smallButton("Push", theme.UploadIcon(), func() { u.noteRecent(s.Name); u.syncPick(s, "push") }))
	}
	bg := canvas.NewRectangle(tint(colGold, 0x16))
	bg.StrokeColor = colBorder
	bg.StrokeWidth = 1
	bg.CornerRadius = 8
	header := container.NewStack(bg, container.NewPadded(container.NewVBox(
		container.NewBorder(nil, nil, nil, container.NewVBox(top), titleBlock), quick)))

	tabs := container.NewAppTabs(
		container.NewTabItem("Overview", u.siteOverview(s)),
		container.NewTabItem("Database", scrollPad(u.siteDatabase(s))),
	)
	if s.Kind == "wordpress" || s.Kind == "php" || s.Host == "pantheon" || s.Pantheon != "" {
		tabs.Append(container.NewTabItem("Pantheon", scrollPad(u.sitePantheon(s))))
	}
	if s.Kind != "node" {
		logs := "Logs"
		if s.RecentErrors > 0 {
			logs = fmt.Sprintf("Logs (%d)", s.RecentErrors)
		}
		tabs.Append(container.NewTabItem(logs, scrollPad(u.logsSection(s))))
		tabs.Append(container.NewTabItem("Snapshots", scrollPad(u.snapshotsSection(s))))
	}
	for _, t := range tabs.Items {
		if strings.HasPrefix(t.Text, u.siteTab) && u.siteTab != "" {
			tabs.Select(t)
		}
	}
	tabs.OnSelected = func(t *container.TabItem) { u.siteTab = strings.SplitN(t.Text, " ", 2)[0] }
	return container.NewBorder(header, nil, nil, nil, tabs)
}

func scrollPad(o fyne.CanvasObject) fyne.CanvasObject {
	return container.NewVScroll(container.NewPadded(o))
}

// smallButton is a quick action in a site's header.
func smallButton(label string, icon fyne.Resource, fn func()) *widget.Button {
	b := widget.NewButtonWithIcon(label, icon, fn)
	b.Importance = widget.LowImportance
	return b
}

// siteOverview is the Overview tab: problems, the site's settings and its
// database at a glance, and the last pull.
// served reports whether SiteMan's web server and PHP are on, so its sites
// open in a browser.
func (u *ui) served() bool { return u.st.Parts.Web && u.st.Parts.PHP }

// notServed explains on a site's page why it doesn't open, with the fix.
func (u *ui) notServed() fyne.CanvasObject {
	var off []string
	want := map[string]bool{}
	if !u.st.Parts.Web {
		off, want["web"] = append(off, "web server"), true
	}
	if !u.st.Parts.PHP {
		off, want["php"] = append(off, "PHP"), true
	}
	b := widget.NewButton("Turn On", func() {
		if u.webChoice() != webCaddy && u.webChoice() != webOff {
			u.pickWeb(webCaddy)
		}
		u.setParts(want, nil)
	})
	b.Importance = widget.HighImportance
	verb := map[bool]string{true: "are", false: "is"}[len(off) > 1]
	return alert(problem{"Not being served", "SiteMan's " + strings.Join(off, " and ") + " " + verb + " off, so this site doesn't open. Everything else here works.", b})
}

func (u *ui) siteOverview(s api.SiteView) fyne.CanvasObject {
	secure := widget.NewCheck("", func(on bool) {
		if on != s.Secure {
			u.call("POST", "/v1/sites/"+s.Name+"/secure", map[string]bool{"secure": on})
		}
	})
	secure.SetChecked(s.Secure)

	auto := "Auto (" + s.PHP.Version + ", " + phpWhy(s.PHP.Source) + ")"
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
		if strings.HasPrefix(v, "Auto") {
			v = ""
		}
		u.call("POST", "/v1/sites/"+s.Name+"/php", map[string]string{"version": v})
	}
	domains := widget.NewLabel(strings.Join(s.Domains, ", ") + ", *." + s.Domains[0])
	domains.Wrapping = fyne.TextWrapWord
	siteRows := []fyne.CanvasObject{
		kv("PHP", phpSel),
		kv("HTTPS", secure),
		container.NewBorder(nil, nil, widget.NewLabel("Domains"), nil, domains),
	}
	if s.Node.Version != "" {
		siteRows = append(siteRows, kv("Node", widget.NewLabel(s.Node.Version+" ("+phpWhy(s.Node.Source)+")")))
	}
	if s.Host != "" {
		siteRows = append(siteRows, kv("Hosted on", widget.NewLabel(string(s.Host))))
	}

	server := "MariaDB " + s.MariaDB.Version
	if p := strings.Split(s.DBHost, ":"); len(p) == 2 {
		server += " · port " + p[1]
	}
	dbRows := []fyne.CanvasObject{
		kv("Database", widget.NewLabel(s.DB)),
		kv("Server", widget.NewLabel(server)),
	}
	if c := s.WPConfig; c != nil {
		state := map[string]string{"written": "by SiteMan", "theirs": "yours"}[c.State]
		if c.File != "" {
			dbRows = append(dbRows, kv("Local config", widget.NewLabel(filepath.Base(c.File)+" ("+state+")")))
		} else {
			dbRows = append(dbRows, kv("Local config", widget.NewLabel("none")))
		}
	}
	if s.Kind == "wordpress" {
		debug := widget.NewCheck("", func(on bool) {
			if on != s.Debug {
				u.call("POST", "/v1/sites/"+s.Name+"/debug", map[string]bool{"on": on})
			}
		})
		debug.SetChecked(s.Debug)
		dbRows = append(dbRows, kv("Debug mode", debug))
	}

	var body []fyne.CanvasObject
	if !u.served() {
		body = append(body, u.notServed())
	}
	for _, p := range s.Problems {
		body = append(body, alert(problem{"Needs a look", p, nil}))
	}
	if s.RecentErrors > 0 {
		logs := widget.NewButton("View Logs", func() { u.logWindow(s.Name) })
		body = append(body, alert(problem{fmt.Sprintf("%d PHP error%s in the last 24 hours", s.RecentErrors, plural(s.RecentErrors)),
			"Errors and warnings from this site's PHP log.", logs}))
	}
	body = append(body, container.NewGridWithColumns(2, group(siteRows...), group(dbRows...)))
	if p := s.LastPull; p != nil {
		what := map[[2]bool]string{{true, true}: "database and files", {true, false}: "database", {false, true}: "files"}[[2]bool{p.DB, p.Files}]
		var again fyne.CanvasObject
		if s.Pantheon == p.Site {
			b := widget.NewButton("Pull Again", func() { u.noteRecent(s.Name); u.syncDialog(s, "pull", p.Env) })
			again = b
		}
		body = append(body, group(row("Last pull", fmt.Sprintf("%s from %s.%s, %s", what, p.Site, p.Env, ago(p.Time)), again)))
	}
	if s.Linked {
		remove := widget.NewButtonWithIcon("Remove", theme.ContentRemoveIcon(), func() {
			dialog.ShowConfirm("Remove "+s.Name+"?", "SiteMan stops serving it. The folder, its files and its database stay, and adding it again brings it back.", func(ok bool) {
				if ok {
					u.selectedSite = ""
					u.call("DELETE", "/v1/sites/"+s.Name, nil)
				}
			}, u.win)
		})
		remove.Importance = widget.LowImportance
		body = append(body, row("Remove from SiteMan", "Stops serving it here. Deletes nothing.", remove))
	}
	return scrollPad(container.NewVBox(body...))
}

// siteDatabase is the Database tab: which server, how to log in, and the
// local config file.
func (u *ui) siteDatabase(s api.SiteView) fyne.CanvasObject {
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
		kv("Server", container.NewGridWrap(fyne.NewSize(240, 38), dbSel)),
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
			snippet := widget.NewButton("Copy Snippet", func() { u.app.Clipboard().SetContent(siteenv.Snippet) })
			localRows = append(localRows, row(filepath.Base(c.File), "Yours, not SiteMan's", snippet, take),
				muted("Paste the snippet into it to use SiteMan's database and address under SiteMan (your own values stay for elsewhere), or let SiteMan manage the file."))
		default:
			localRows = append(localRows, row("No local file", ""), muted(c.Note))
		}
	}

	out := []fyne.CanvasObject{section("Database", dbRows...)}
	if len(localRows) > 0 {
		out = append(out, section("Local config", localRows...))
	}
	if s.EnvFile != "" {
		out = append(out, u.siteEnv(s)...)
	}
	return container.NewVBox(out...)
}

// sitePantheon is the Pantheon tab.
func (u *ui) sitePantheon(s api.SiteView) fyne.CanvasObject {
	return u.pantheonSection(s)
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

// siteEnv is the site's environment variables: SITEMAN_* always, Pantheon's
// when switched on.
func (u *ui) siteEnv(s api.SiteView) []fyne.CanvasObject {
	snippet := widget.NewButton("Copy Snippet", func() { u.app.Clipboard().SetContent(siteenv.Snippet) })
	rows := []fyne.CanvasObject{
		row("SITEMAN_* variables", "Always on, in the browser and in php/wp commands", snippet),
		muted("SITEMAN=1, SITEMAN_DB_NAME, SITEMAN_DB_USER, SITEMAN_DB_PASSWORD, SITEMAN_DB_HOST, SITEMAN_URL, SITEMAN_SMTP_HOST and SITEMAN_SMTP_PORT. The snippet reads them in your own wp-config-local.php."),
	}
	pan := widget.NewCheck("", func(on bool) {
		if on != s.PantheonEnv {
			u.call("POST", "/v1/sites/"+s.Name+"/pantheon-env", map[string]bool{"on": on})
		}
	})
	pan.SetChecked(s.PantheonEnv)
	rows = append(rows, row("Pantheon-style variables", "Like Lando, for Pantheon's own wp-config.php", pan),
		muted("PANTHEON_ENVIRONMENT=lando, DB_NAME, DB_HOST, DB_PORT, DB_USER, DB_PASSWORD, keys and salts, so Pantheon's committed wp-config.php works with no local file. Pantheon-only plugin code wakes up too."))
	return []fyne.CanvasObject{section("Environment variables", rows...)}
}
