package main

import (
	"fmt"
	"net/url"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/layout"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	"forgesites/internal/api"
	"forgesites/internal/gitclone"
	"forgesites/internal/siteenv"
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
		hay := strings.ToLower(s.Name + " " + strings.Join(s.Domains, " ") + " " + s.Path + " " + s.Pantheon + " " + string(s.Kind) + " " + string(s.Host) + " php " + s.PHP.Version + " " + branchName(s.Git))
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
			text := container.New(layout.NewCustomPaddedLayout(-4, -4, 0, 0), container.NewVBox(name, container.New(layout.NewCustomPaddedLayout(-14, 0, 0, 0), sub)))
			return container.NewBorder(nil, nil, nil, container.NewCenter(tags), text)
		},
		func(i widget.ListItemID, o fyne.CanvasObject) {
			s := sites[i]
			b := o.(*fyne.Container)
			v := b.Objects[0].(*fyne.Container).Objects[0].(*fyne.Container)
			v.Objects[0].(*widget.Label).SetText(s.Name)
			sub := "PHP " + s.PHP.Version
			if b := branchName(s.Git); b != "" {
				sub += " · " + b
				if s.Git.Changed > 0 {
					sub += fmt.Sprintf(" (%d changed)", s.Git.Changed)
				}
			}
			v.Objects[1].(*fyne.Container).Objects[0].(*widget.Label).SetText(sub)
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
	plus := iconButton(theme.ContentAddIcon(), "Add a site", u.addSite)
	title := widget.NewLabelWithStyle("Sites", fyne.TextAlignLeading, fyne.TextStyle{Bold: true})
	top := container.NewVBox(container.NewBorder(nil, nil, title, plus), u.siteFilterEntry, gap(4))
	right := detailPane(detail)
	if banner := u.webBanner(); len(banner) > 0 {
		right = detailPane(container.NewBorder(container.NewVBox(banner...), nil, nil, nil, detail))
	}
	return container.New(&fixedSide{width: 250}, sidePanel(top, list), right)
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

	// Header: the name and its tags, the address and folder under them,
	// Open Site on the right, then a row of quiet actions.
	name := canvas.NewText(s.Name, theme.Color(theme.ColorNameForeground))
	name.TextSize = 20
	name.TextStyle = fyne.TextStyle{Bold: true}
	tags := container.NewHBox(name)
	if s.Pantheon != "" {
		tags.Add(container.NewCenter(badge("PANTHEON", colAccent)))
	}
	if len(s.WPEngine) > 0 {
		tags.Add(container.NewCenter(badge("WP ENGINE", colAccent)))
	}
	if kind := strings.ToUpper(string(s.Kind)); kind != "" {
		tags.Add(container.NewCenter(badge(kind, colMuted)))
	}
	if s.Multisite {
		tags.Add(container.NewCenter(badge("MULTISITE", colMuted)))
	}
	openSite := widget.NewButton("Open Site", func() { u.noteRecent(s.Name); _ = openPath(s.URL) })
	openSite.Importance = widget.HighImportance
	top := container.NewHBox()
	if s.Kind == "wordpress" {
		wp := widget.NewButton("WP Admin", func() { u.noteRecent(s.Name); _ = openPath(strings.TrimSuffix(s.URL, "/") + "/wp-admin/") })
		wp.Importance = widget.LowImportance
		top.Add(wp)
	}
	top.Add(openSite)
	if !u.served() {
		for _, o := range top.Objects {
			o.(*widget.Button).Disable()
		}
	}
	path := note(s.Path)
	path.Truncation = fyne.TextTruncateEllipsis
	where := container.NewBorder(nil, nil, widget.NewHyperlink(s.URL, link), nil, path)

	quick := container.NewHBox(
		smallButton("Folder", theme.FolderOpenIcon(), func() { u.noteRecent(s.Name); _ = openPath(toWindowsPath(s.Path)) }),
		smallButton("Terminal", theme.MediaPlayIcon(), func() { u.noteRecent(s.Name); _ = openTerminal(s.Path) }),
		smallButton("Code", codeIcon, func() { u.noteRecent(s.Name); u.openCode(s.Path) }),
	)
	if dbURL := u.adminerURL(s); dbURL != "" {
		quick.Add(smallButton("Adminer", theme.StorageIcon(), func() { u.noteRecent(s.Name); _ = openPath(dbURL) }))
	}
	if link := u.forgeDBLink(s); link != "" && forgeDBInstalled() {
		quick.Add(smallButton("ForgeDB", theme.StorageIcon(), func() {
			u.noteRecent(s.Name)
			if err := openForgeDB(link); err != nil {
				dialog.ShowError(err, u.win)
			}
		}))
	}
	if s.Git != nil && forgeGITExe() != "" {
		quick.Add(smallButton("ForgeGIT", gitIcon, func() {
			u.noteRecent(s.Name)
			if err := openForgeGIT(toWindowsPath(s.Path)); err != nil {
				dialog.ShowError(err, u.win)
			}
		}))
	}
	if u.siteShare(s.Name) == nil {
		quick.Add(smallButton("Share", theme.MailForwardIcon(), func() { u.noteRecent(s.Name); u.shareDialog(s) }))
	}
	if s.Pantheon != "" || len(s.WPEngine) > 0 {
		quick.Add(smallButton("Pull", theme.DownloadIcon(), func() { u.noteRecent(s.Name); u.pullPick(s) }))
	}
	header := container.NewVBox(
		container.NewBorder(nil, nil, nil, container.NewCenter(top), tags),
		where,
		container.New(layout.NewCustomPaddedLayout(0, 0, -8, 0), quick),
	)

	// Tabs: Overview, Database (with its snapshots), Hosting (Pantheon and
	// WP Engine) and Logs. Older tab names still find their new home.
	tabs := container.NewAppTabs(
		container.NewTabItem("Overview", u.siteOverview(s)),
		container.NewTabItem("Database", scrollPad(container.NewVBox(u.siteDatabase(s), u.snapshotsSection(s)))),
	)
	if s.Kind == "wordpress" || s.Kind == "php" || s.Host == "pantheon" || s.Pantheon != "" || len(s.WPEngine) > 0 {
		var hosting []fyne.CanvasObject
		if s.Kind == "wordpress" || s.Kind == "php" || s.Host == "pantheon" || s.Pantheon != "" {
			hosting = append(hosting, u.sitePantheon(s))
		}
		if s.Kind == "wordpress" || len(s.WPEngine) > 0 {
			hosting = append(hosting, u.siteWPEngine(s))
		}
		tabs.Append(container.NewTabItem("Hosting", scrollPad(container.NewVBox(hosting...))))
	}
	if s.Kind != "node" {
		logs := "Logs"
		if s.RecentErrors > 0 {
			logs = fmt.Sprintf("Logs (%d)", s.RecentErrors)
		}
		tabs.Append(container.NewTabItem(logs, scrollPad(u.logsSection(s))))
	}
	want := map[string]string{"Pantheon": "Hosting", "WP": "Hosting", "Snapshots": "Database"}[u.siteTab]
	if want == "" {
		want = u.siteTab
	}
	for _, t := range tabs.Items {
		if want != "" && strings.HasPrefix(t.Text, want) {
			tabs.Select(t)
		}
	}
	tabs.OnSelected = func(t *container.TabItem) { u.siteTab = strings.SplitN(t.Text, " ", 2)[0] }
	return container.NewBorder(container.NewVBox(header, gap(2)), nil, nil, nil, tabs)
}

// pullPick pulls from the site's host; with both Pantheon and WP Engine
// linked it asks which.
func (u *ui) pullPick(s api.SiteView) {
	var from []string
	if s.Pantheon != "" {
		from = append(from, "Pantheon ("+s.Pantheon+")")
	}
	for _, w := range s.WPEngine {
		from = append(from, "WP Engine ("+w.Install+")")
	}
	run := func(i int) {
		if s.Pantheon != "" {
			if i == 0 {
				u.syncPick(s, "pull")
				return
			}
			i--
		}
		u.wpePullDialog(s, s.WPEngine[i].Install)
	}
	if len(from) == 1 {
		run(0)
		return
	}
	var d dialog.Dialog
	var btns []fyne.CanvasObject
	for i, f := range from {
		i := i
		b := widget.NewButtonWithIcon(f, theme.DownloadIcon(), func() { d.Hide(); run(i) })
		b.Alignment = widget.ButtonAlignLeading
		btns = append(btns, b)
	}
	d = dialog.NewCustom("Pull "+s.Name+" from", "Cancel", container.NewVBox(btns...), u.win)
	d.Show()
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
// served reports whether ForgeSites' web server and PHP are on, so its sites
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
	return alert(problem{"Not being served", "ForgeSites' " + strings.Join(off, " and ") + " " + verb + " off, so this site doesn't open. Everything else here works.", b})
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
		state := map[string]string{"written": "by ForgeSites", "theirs": "yours"}[c.State]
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
	if sh := u.shareRow(s); sh != nil {
		body = append(body, sh)
	}
	body = append(body, container.NewGridWithColumns(2, group(siteRows...), group(dbRows...)))
	if g := u.gitRow(s); g != nil {
		body = append(body, g)
	}
	if s.Kind == "wordpress" {
		body = append(body, u.mediaRow(s))
	}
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
			dialog.ShowConfirm("Remove "+s.Name+"?", "ForgeSites stops serving it. The folder, its files and its database stay, and adding it again brings it back.", func(ok bool) {
				if ok {
					u.selectedSite = ""
					u.call("DELETE", "/v1/sites/"+s.Name, nil)
				}
			}, u.win)
		})
		remove.Importance = widget.LowImportance
		body = append(body, row("Remove from ForgeSites", "Stops serving it here. Deletes nothing.", remove))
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
	host, port := splitHostPort(s.DBHost)
	var copyAll *widget.Button
	copyAll = widget.NewButtonWithIcon("Copy All", theme.ContentCopyIcon(), func() {
		u.copyText(copyAll, dbDetails(host, port, u.st.DBUser, u.st.DBPassword, s.DB))
	})
	copyAll.Importance = widget.LowImportance
	change := widget.NewButton("Change Password", u.changeDBPassword)
	change.Importance = widget.LowImportance
	imp := widget.NewButton("Import Database...", func() { u.importDialog(s) })
	imp.Importance = widget.LowImportance
	actions := container.NewHBox(layout.NewSpacer(), imp, change, copyAll)
	if dbURL := u.adminerURL(s); dbURL != "" {
		open := widget.NewButtonWithIcon("Open in Adminer", theme.StorageIcon(), func() { _ = openPath(dbURL) })
		open.Importance = widget.HighImportance
		actions.Add(open)
	}
	dbRows := []fyne.CanvasObject{
		u.copyKV("Database", s.DB),
		kv("Server", container.NewGridWrap(fyne.NewSize(240, 38), dbSel)),
		u.copyKV("Host", host),
		u.copyKV("Port", port),
		u.copyKV("User", u.st.DBUser),
		u.copyKV("Password", u.st.DBPassword),
		actions,
	}
	if extra := u.siteServiceRows(s); extra != nil {
		dbRows = append(dbRows, extra...)
	}
	if s.WantsMariaDB != "" && s.WantsMariaDB != s.MariaDB.Version {
		dbRows = append(dbRows, muted("pantheon.yml asks for MariaDB "+s.WantsMariaDB+". The shared server works for most sites; switch this one above if it doesn't."))
	}

	// The local config file ForgeSites writes for WordPress sites.
	var localRows []fyne.CanvasObject
	if c := s.WPConfig; c != nil {
		switch c.State {
		case "written":
			localRows = append(localRows, row(filepath.Base(c.File), "Written by ForgeSites, kept out of git"))
		case "theirs":
			take := widget.NewButton("Let ForgeSites manage it", func() {
				dialog.ShowConfirm("Replace "+filepath.Base(c.File)+"?",
					"ForgeSites keeps your current file as "+filepath.Base(c.File)+".before-forgesites and writes its own. Add your own settings below its END line.",
					func(ok bool) {
						if ok {
							u.call("POST", "/v1/sites/"+s.Name+"/wpconfig", map[string]bool{"replace": true})
						}
					}, u.win)
			})
			snippet := widget.NewButton("Copy Snippet", func() { u.app.Clipboard().SetContent(siteenv.Snippet) })
			localRows = append(localRows, row(filepath.Base(c.File), "Yours, not ForgeSites'", snippet, take),
				muted("Paste the snippet into it to use ForgeSites' database and address under ForgeSites (your own values stay for elsewhere), or let ForgeSites manage the file."))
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

// addSite adds a site: a folder already in WSL, or a Git repository cloned
// into the sites folder.
func (u *ui) addSite() {
	// A folder already in WSL.
	path := widget.NewEntry()
	path.SetPlaceHolder("/var/www/websites/my-site")
	browse := widget.NewButtonWithIcon("", theme.FolderOpenIcon(), func() { u.pickFolder(path.SetText) })
	folderPane := widget.NewForm(widget.NewFormItem("Folder in WSL", container.NewBorder(nil, nil, nil, browse, path)))

	// A repository to clone.
	sitesDir := "/var/www/websites"
	if f := u.st.Settings.ScanFolders; len(f) > 0 {
		sitesDir = f[0]
	}
	repo := widget.NewEntry()
	repo.SetPlaceHolder("git@bitbucket.org:team/site.git or https://bitbucket.org/team/site.git")
	folder := widget.NewEntry()
	folder.SetPlaceHolder("default: the repository's name")
	where := note("")
	var proto *widget.RadioGroup
	showWhere := func() {
		r, err := gitclone.Parse(repo.Text)
		if err != nil {
			where.SetText("Goes into " + sitesDir + "/<folder>")
			return
		}
		dir := strings.TrimSpace(folder.Text)
		if dir == "" {
			dir = r.Name()
		}
		addr := r.SSH()
		if proto.Selected == "HTTPS" {
			addr = r.HTTPS()
		}
		where.SetText("Clones " + addr + " into " + sitesDir + "/" + dir)
	}
	proto = widget.NewRadioGroup([]string{"SSH", "HTTPS"}, func(string) { showWhere() })
	proto.Horizontal = true
	proto.Required = true
	proto.SetSelected("SSH")
	repo.OnChanged = func(v string) {
		if strings.HasPrefix(strings.TrimSpace(v), "http") {
			proto.SetSelected("HTTPS")
		} else if strings.Contains(v, "@") && strings.Contains(v, ":") {
			proto.SetSelected("SSH")
		}
		showWhere()
	}
	folder.OnChanged = func(string) { showWhere() }
	var keyBtn *widget.Button
	keyBtn = widget.NewButtonWithIcon("Copy My SSH Key", theme.ContentCopyIcon(), func() {
		go func() {
			out, err := wslRun(false, "forgesites ssh-key --create")
			fyne.Do(func() {
				if err != nil {
					dialog.ShowError(fmt.Errorf("%s", strings.TrimSpace(out)), u.win)
					return
				}
				u.copyText(keyBtn, strings.TrimSpace(out))
			})
		}()
	})
	keyBtn.Importance = widget.LowImportance
	showWhere()
	clonePane := container.NewVBox(
		widget.NewForm(
			widget.NewFormItem("Repository", repo),
			widget.NewFormItem("Clone over", container.NewHBox(proto, layout.NewSpacer(), keyBtn)),
			widget.NewFormItem("Folder name", folder),
		),
		where,
		muted("SSH uses your WSL SSH key: add it once to your Bitbucket account (Personal settings > SSH keys). HTTPS uses a saved login (Git Credential Manager)."),
	)

	// The same for both.
	name := widget.NewEntry()
	name.SetPlaceHolder("default: the folder name")
	phpSel := widget.NewSelect(append([]string{"From the project"}, u.st.PHP...), nil)
	phpSel.SetSelected("From the project")
	secure := widget.NewCheck("Serve over HTTPS", nil)
	common := widget.NewForm(widget.NewFormItem("Name", name), widget.NewFormItem("PHP", phpSel), widget.NewFormItem("", secure))

	const fromFolder, fromRepo = "A folder in WSL", "Clone a Git repository"
	pane := container.NewStack(folderPane)
	var dlg *dialog.ConfirmDialog
	var body *fyne.Container
	mode := widget.NewRadioGroup([]string{fromFolder, fromRepo}, func(v string) {
		if v == fromRepo {
			pane.Objects = []fyne.CanvasObject{clonePane}
		} else {
			pane.Objects = []fyne.CanvasObject{folderPane}
		}
		pane.Refresh()
		if dlg != nil {
			// The dialog sizes itself once: grow it for the taller pane.
			h := body.MinSize().Height + 130
			dlg.Resize(fyne.NewSize(680, float32(max(420, h))))
		}
	})
	mode.Horizontal = true
	mode.Required = true
	mode.SetSelected(fromFolder)

	body = container.NewVBox(mode, widget.NewSeparator(), pane, widget.NewSeparator(), common)
	dlg = dialog.NewCustomConfirm("Add a site", "Add", "Cancel", body, func(ok bool) {
		if !ok {
			return
		}
		v := phpSel.Selected
		if strings.HasPrefix(v, "From") {
			v = ""
		}
		siteName := strings.TrimSpace(name.Text)
		if mode.Selected == fromFolder {
			u.selectedSite = siteName
			u.call("POST", "/v1/sites", api.AddRequest{Path: strings.TrimSpace(path.Text),
				Name: siteName, PHP: v, Secure: secure.Checked})
			return
		}
		r, err := gitclone.Parse(repo.Text)
		if err != nil {
			dialog.ShowError(err, u.win)
			return
		}
		args := []string{"forgesites", "clone", shq(r.SSH())}
		if proto.Selected == "HTTPS" {
			args = []string{"forgesites", "clone", shq(r.HTTPS()), "--https"}
		}
		dir := strings.TrimSpace(folder.Text)
		if dir != "" {
			args = append(args, "--folder", shq(dir))
		} else {
			dir = r.Name()
		}
		if siteName != "" {
			args = append(args, "--name", shq(siteName))
		}
		if v != "" {
			args = append(args, "--php", shq(v))
		}
		if secure.Checked {
			args = append(args, "--secure")
		}
		if siteName == "" {
			siteName = dir
		}
		u.selectedSite = siteName
		u.cloneSite(sitesDir, strings.Join(args, " "))
	}, u.win)
	dlg.Resize(fyne.NewSize(680, 420))
	dlg.Show()
}

// cloneSite runs the clone as the WSL user, first making sure (as root)
// that the sites folder exists and the user can write to it.
func (u *ui) cloneSite(sitesDir, cmd string) {
	go func() {
		user, err := wslUser()
		if err != nil || user == "" || user == "root" {
			fyne.Do(func() { u.runLive("Cloning", false, "mkdir -p "+shq(sitesDir)+" && "+cmd) })
			return
		}
		script := "mkdir -p " + shq(sitesDir) + " && { runuser -u " + shq(user) + " -- test -w " + shq(sitesDir) +
			" || chown " + shq(user) + ": " + shq(sitesDir) + "; } && runuser -l " + shq(user) + " -c " + shq(cmd)
		fyne.Do(func() { u.runLive("Cloning", true, script) })
	}()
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

// siteEnv is the site's environment variables: FORGESITES_* always, Pantheon's
// when switched on.
func (u *ui) siteEnv(s api.SiteView) []fyne.CanvasObject {
	snippet := widget.NewButton("Copy Snippet", func() { u.app.Clipboard().SetContent(siteenv.Snippet) })
	rows := []fyne.CanvasObject{
		row("FORGESITES_* variables", "Always on, in the browser and in php/wp commands", snippet),
		muted("FORGESITES=1, FORGESITES_DB_NAME, FORGESITES_DB_USER, FORGESITES_DB_PASSWORD, FORGESITES_DB_HOST, FORGESITES_URL, FORGESITES_SMTP_HOST and FORGESITES_SMTP_PORT. The snippet reads them in your own wp-config-local.php."),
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

// copyKV is a label and value with a button that copies the value.
func (u *ui) copyKV(label, value string) fyne.CanvasObject {
	var b *widget.Button
	b = iconButton(theme.ContentCopyIcon(), "Copy", func() { u.copyText(b, value) })
	return kv(label, container.NewHBox(widget.NewLabel(value), b))
}

// copyText puts text on the clipboard; the button shows a tick for a moment.
func (u *ui) copyText(b *widget.Button, text string) {
	u.app.Clipboard().SetContent(text)
	if b == nil {
		return
	}
	icon := b.Icon
	b.SetIcon(theme.ConfirmIcon())
	time.AfterFunc(1500*time.Millisecond, func() { fyne.Do(func() { b.SetIcon(icon) }) })
}

// splitHostPort splits "127.0.0.1:3306"; the port is 3306 when missing.
func splitHostPort(hp string) (string, string) {
	if h, p, ok := strings.Cut(hp, ":"); ok {
		return h, p
	}
	if hp == "" {
		hp = "127.0.0.1"
	}
	return hp, "3306"
}

// dbDetails is every connection detail in one block, for database apps.
func dbDetails(host, port, user, password, db string) string {
	return fmt.Sprintf("Host: %s\nPort: %s\nUser: %s\nPassword: %s\nDatabase: %s\n\nmysql -h %s -P %s -u %s -p%s %s\n",
		host, port, user, password, db, host, port, user, password, db)
}

// changeDBPassword sets the password of ForgeSites' MariaDB user. ForgeSites
// changes it on every server and rewrites every site's local config.
func (u *ui) changeDBPassword() {
	pw := widget.NewEntry()
	pw.SetText(u.st.DBPassword)
	pw.Validator = func(v string) error {
		if !dbPasswordRe.MatchString(v) {
			return fmt.Errorf("letters, digits and _ only, up to 32")
		}
		return nil
	}
	body := container.NewVBox(
		muted("One password for ForgeSites' database user, used by every site. Something easy to type is fine: MariaDB only takes connections from this computer."),
		pw,
		muted("ForgeSites changes it in MariaDB and updates every site's local config and environment variables by itself."),
	)
	d := dialog.NewCustomConfirm("Database password", "Change", "Cancel", body, func(ok bool) {
		v := strings.TrimSpace(pw.Text)
		if !ok || v == u.st.DBPassword {
			return
		}
		if pw.Validate() != nil {
			dialog.ShowError(fmt.Errorf("Use only letters, digits and _ (up to 32)."), u.win)
			return
		}
		u.call("POST", "/v1/mariadb/password", map[string]string{"password": v})
	}, u.win)
	d.Resize(fyne.NewSize(520, 240))
	d.Show()
}

var dbPasswordRe = regexp.MustCompile(`^[A-Za-z0-9_]{1,32}$`)

// forgeDBLink opens the site's database in ForgeDB (forgedb://open, which
// ForgeDB accepts only for MySQL on this computer), "" when it has none.
func (u *ui) forgeDBLink(s api.SiteView) string {
	if s.DB == "" || u.st.DBUser == "" {
		return ""
	}
	host, port := splitHostPort(s.DBHost)
	q := url.Values{
		"name":     {s.Name},
		"driver":   {"mysql"},
		"host":     {host},
		"port":     {port},
		"user":     {u.st.DBUser},
		"password": {u.st.DBPassword},
		"database": {s.DB},
	}
	return "forgedb://open?" + q.Encode()
}

// adminerURL opens the site's database in Adminer, "" when there's no
// Adminer or no database.
func (u *ui) adminerURL(s api.SiteView) string {
	if u.st.Adminer == "" || s.DB == "" {
		return ""
	}
	q := url.Values{"db": {s.DB}}
	if _, port := splitHostPort(s.DBHost); s.MariaDB.Source == "isolated" && port != "" {
		q.Set("port", port)
	}
	return u.st.Adminer + "/?" + q.Encode()
}
