package main

import (
	"fmt"
	"slices"
	"sort"
	"strings"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/layout"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	"siteman/internal/api"
)

// The versions offered for install. PHP comes from the ondrej/php PPA,
// MariaDB from mariadb.org; Pantheon sites use 10.4 and 10.6.
var (
	phpVersions     = []string{"8.5", "8.4", "8.3", "8.2", "8.1", "8.0", "7.4"}
	mariadbVersions = []string{"11.8", "11.4", "10.11", "10.6", "10.5", "10.4"}
)

// sitesButton is a "3 sites" button that lists the sites matching match,
// each with how it got that version, and opens one in the Sites page.
func (u *ui) sitesButton(title string, match func(api.SiteView) bool, why func(api.SiteView) string) fyne.CanvasObject {
	var list []api.SiteView
	for _, s := range u.sites {
		if match(s) {
			list = append(list, s)
		}
	}
	if len(list) == 0 {
		return nil
	}
	sort.Slice(list, func(i, j int) bool { return list[i].Name < list[j].Name })
	b := widget.NewButtonWithIcon(fmt.Sprintf("%d site%s", len(list), plural(len(list))), theme.ListIcon(), nil)
	b.OnTapped = func() {
		var rows []fyne.CanvasObject
		var d dialog.Dialog
		for _, s := range list {
			s := s
			open := widget.NewButton("Open", func() {
				d.Hide()
				u.selectedSite = s.Name
				u.nav.Select(u.pageIndex("Sites"))
				u.redraw()
			})
			rows = append(rows, row(s.Name, s.Domains[0]+" · "+why(s), open))
		}
		d = dialog.NewCustom(title, "Close", container.NewVScroll(group(rows...)), u.win)
		d.Resize(fyne.NewSize(560, 420))
		d.Show()
	}
	return b
}

func (u *ui) sitesUsing(match func(api.SiteView) bool) int {
	n := 0
	for _, s := range u.sites {
		if match(s) {
			n++
		}
	}
	return n
}

func (u *ui) phpPage() fyne.CanvasObject {
	if !u.connected() {
		return u.notConnected("PHP")
	}
	versions := append([]string(nil), phpVersions...)
	for _, v := range u.st.PHP {
		if !slices.Contains(versions, v) {
			versions = append(versions, v)
		}
	}
	sort.Slice(versions, func(i, j int) bool { return lessVersion(versions[j], versions[i]) })
	var rows []fyne.CanvasObject
	for _, v := range versions {
		v := v
		installed := slices.Contains(u.st.PHP, v)
		n := u.sitesUsing(func(s api.SiteView) bool { return s.PHP.Version == v })
		detail := "Not installed"
		if installed {
			detail = "Installed"
		}
		_ = n
		title := container.NewHBox(widget.NewLabelWithStyle("PHP "+v, fyne.TextAlignLeading, fyne.TextStyle{Bold: true}))
		if v == u.st.Settings.DefaultPHP {
			title.Add(badge("Default", colAccent))
		}
		if !installed && n > 0 {
			title.Add(badge("Needed", colBad))
		}
		var right []fyne.CanvasObject
		if b := u.sitesButton("Sites on PHP "+v, func(s api.SiteView) bool { return s.PHP.Version == v },
			func(s api.SiteView) string { return phpWhy(s.PHP.Source) }); b != nil {
			right = append(right, b)
		}
		if installed {
			right = append(right, widget.NewButton("Extensions", func() { u.extensionsDialog(v) }))
		}
		if installed && v != u.st.Settings.DefaultPHP {
			right = append(right, widget.NewButton("Make Default", func() {
				u.call("POST", "/v1/settings", api.Settings{DefaultPHP: v})
			}))
		}
		if !installed {
			right = append(right, widget.NewButtonWithIcon("Install", theme.DownloadIcon(), func() {
				u.runLive("Installing PHP "+v, true, "siteman php install "+v)
			}))
		}
		left := container.NewVBox(title, note(detail))
		rows = append(rows, container.NewBorder(nil, nil,
			container.NewHBox(widget.NewIcon(theme.FileTextIcon()), left), container.NewHBox(right...)))
	}
	return pageLayout("PHP",
		"Every installed version runs its own PHP-FPM pool in WSL. Sites use the version in pantheon.yml, then the one you pick, then the default.",
		nil,
		section("Versions", rows...),
		muted("Installed with apt from the ondrej/php PPA, with the WordPress extensions (mysql, gd, imagick, intl, mbstring, xml, zip, redis...)."),
	)
}

func (u *ui) servicesPage() fyne.CanvasObject {
	if !u.connected() {
		return u.notConnected("Services")
	}
	type svc struct {
		key, name, detail string
		ok                bool
	}
	running := map[string]bool{}
	for _, p := range u.st.Procs {
		running[p.Name] = p.Running
	}
	set := u.st.Settings
	dbOK, dbDetail := false, "Not running"
	if u.st.MariaDBOff {
		dbDetail = "Stopped"
	}
	for _, d := range u.st.MariaDB {
		if d.Default {
			dbOK = d.Ready
			if !u.st.MariaDBOff {
				dbDetail = fmt.Sprintf("%s · Port %d", d.Version, d.Port)
			}
		}
	}
	if n := len(u.st.MariaDB); n > 1 {
		dbDetail += fmt.Sprintf(" · %d versions", n)
	}
	core := []svc{
		{"web", "Web server (Caddy)", fmt.Sprintf("Ports %d and %d", set.HTTPPort, set.HTTPSPort), true},
		{"dns", "DNS (*." + set.TLD + ")", fmt.Sprintf("Port %d", set.DNSPort), true},
	}
	dbs := []svc{{"mariadb", "MariaDB", dbDetail, dbOK}}
	var extras []svc
	for _, x := range []extraService{u.redisSvc(), u.searchSvc()} {
		d, state := x.state()
		extras = append(extras, svc{x.key, x.name, d, state == cardOK && x.st.Ready})
	}
	if u.selectedService == "" {
		u.selectedService = "mariadb"
	}

	detail := container.NewStack()
	var listRows []fyne.CanvasObject
	add := func(heading string, items []svc) {
		listRows = append(listRows, muted(heading))
		for _, s := range items {
			s := s
			b := widget.NewButton("", func() {
				u.selectedService = s.key
				detail.Objects = []fyne.CanvasObject{u.serviceDetail(s.key)}
				detail.Refresh()
			})
			b.Importance = widget.LowImportance
			if s.key == u.selectedService {
				b.Importance = widget.MediumImportance
			}
			body := container.NewVBox(
				container.NewHBox(dot(s.ok), widget.NewLabelWithStyle(s.name, fyne.TextAlignLeading, fyne.TextStyle{Bold: true})),
				container.NewHBox(dotSpace(), note(s.detail)))
			listRows = append(listRows, container.NewStack(b, container.NewPadded(body)))
		}
	}
	add("Core", core)
	add("Database", dbs)
	add("Cache and search (off until you turn them on)", extras)
	detail.Objects = []fyne.CanvasObject{u.serviceDetail(u.selectedService)}

	split := container.NewHSplit(container.NewVScroll(container.NewVBox(listRows...)), detail)
	split.Offset = 0.35
	head := stripScroll(pageLayout("Services", "Databases and the tools around your sites. Everything listens on 127.0.0.1 only.", nil))
	return container.NewPadded(container.NewBorder(head, nil, nil, nil, panel(split)))
}

func (u *ui) serviceDetail(key string) fyne.CanvasObject {
	set := u.st.Settings
	var body []fyne.CanvasObject
	switch key {
	case "redis":
		body = u.extraServiceDetail(u.redisSvc())
	case "search":
		body = u.extraServiceDetail(u.searchSvc())
	case "web":
		body = []fyne.CanvasObject{
			widget.NewLabelWithStyle("Web server (Caddy)", fyne.TextAlignLeading, fyne.TextStyle{Bold: true}),
			muted("Built into SiteMan. Serves every site at <name>." + set.TLD + " and its subdomains, with HTTPS from a local certificate authority."),
			group(kv("HTTP port", widget.NewLabel(fmt.Sprint(set.HTTPPort))), kv("HTTPS port", widget.NewLabel(fmt.Sprint(set.HTTPSPort))),
				kv("Sites", widget.NewLabel(fmt.Sprint(len(u.sites))))),
		}
	case "dns":
		body = []fyne.CanvasObject{
			widget.NewLabelWithStyle("DNS (*."+set.TLD+")", fyne.TextAlignLeading, fyne.TextStyle{Bold: true}),
			muted("Answers every ." + set.TLD + " name with 127.0.0.1. On Windows, the SiteMan helper answers ." + set.TLD + " for your browsers (Setup)."),
			group(kv("Port in WSL", widget.NewLabel(fmt.Sprint(set.DNSPort))), kv("Windows", widget.NewLabel("127.0.0.1:53 via the SiteMan helper"))),
		}
	default:
		status := map[string]api.DBStatus{}
		for _, d := range u.st.MariaDB {
			status[d.Version] = d
		}
		versions := append([]string(nil), mariadbVersions...)
		for _, v := range append(append([]string(nil), u.st.MariaDBInstalled...), keys(status)...) {
			if !slices.Contains(versions, v) {
				versions = append(versions, v)
			}
		}
		sort.Slice(versions, func(i, j int) bool { return lessVersion(versions[j], versions[i]) })
		var rows []fyne.CanvasObject
		for _, v := range versions {
			v := v
			st, inUse := status[v]
			installed := slices.Contains(u.st.MariaDBInstalled, v)
			n := u.sitesUsing(func(s api.SiteView) bool { return s.MariaDB.Version == v })
			title := container.NewHBox(widget.NewLabelWithStyle("MariaDB "+v, fyne.TextAlignLeading, fyne.TextStyle{Bold: true}))
			if v == set.MariaDB {
				title.Add(badge("Every site", colAccent))
			}
			if v == u.st.MariaDBSystem {
				title.Add(badge("Ubuntu's", colMuted))
			}
			detail := "Not installed"
			switch {
			case inUse && st.Downloading:
				detail = "Downloading..."
			case inUse && st.Error != "":
				detail = shorten(st.Error, 60)
			case inUse && st.Ready:
				detail = fmt.Sprintf("Running on port %d", st.Port)
			case inUse:
				detail = "Starting"
			case installed:
				detail = "Installed, not in use"
			}
			if inUse && st.Ready && v == set.MariaDB && u.st.MariaDBSource == "system" {
				detail = fmt.Sprintf("Ubuntu's server, port %d", st.Port)
			}
			_ = n
			var right []fyne.CanvasObject
			if b := u.sitesButton("Sites on MariaDB "+v, func(s api.SiteView) bool { return s.MariaDB.Version == v },
				func(s api.SiteView) string {
					return "database " + s.DB + " on " + s.DBHost + ", " + phpWhy(s.MariaDB.Source)
				}); b != nil {
				right = append(right, b)
			}
			if installed && v != set.MariaDB {
				right = append(right, widget.NewButton("Use for Every Site", func() {
					dialog.ShowConfirm("Use MariaDB "+v+" for every site?",
						"Each version keeps its own databases, so the sites' data doesn't move with them. Sites you moved to a version of their own stay on it.",
						func(ok bool) {
							if ok {
								u.call("POST", "/v1/mariadb", map[string]string{"version": v})
							}
						}, u.win)
				}))
			}
			if !installed && !(inUse && st.Downloading) {
				right = append(right, widget.NewButtonWithIcon("Install", theme.DownloadIcon(), func() {
					u.runLive("Installing MariaDB "+v, false, "siteman db install "+v)
				}))
			}
			title.Objects = append([]fyne.CanvasObject{dot(inUse && st.Ready)}, title.Objects...)
			left := container.NewVBox(title, container.NewHBox(dotSpace(), note(detail)))
			rows = append(rows, container.NewBorder(nil, nil, left, container.NewHBox(right...)))
		}
		body = []fyne.CanvasObject{
			container.NewBorder(nil, nil, widget.NewLabelWithStyle("MariaDB", fyne.TextAlignLeading, fyne.TextStyle{Bold: true}), u.mariadbPowerButton()),
			muted(u.mariadbIntro()),
			section("Versions", rows...),
		}
		if u.st.DBUser != "" {
			change := widget.NewButton("Change Password", u.changeDBPassword)
			actions := container.NewHBox(layout.NewSpacer(), change)
			if u.st.Adminer != "" {
				actions.Add(widget.NewButtonWithIcon("Open Adminer", theme.StorageIcon(), func() { _ = openPath(u.st.Adminer) }))
			}
			body = append(body, section("Login (every site)",
				u.copyKV("User", u.st.DBUser),
				u.copyKV("Password", u.st.DBPassword),
				actions))
			if u.st.Adminer != "" {
				body = append(body, muted("Adminer at "+strings.TrimPrefix(u.st.Adminer, "http://")+" opens every database without typing a password. Each site's Database button opens its own."))
			}
		}
	}
	return container.NewVScroll(container.NewPadded(container.NewVBox(body...)))
}

func keys[V any](m map[string]V) []string {
	var out []string
	for k := range m {
		out = append(out, k)
	}
	return out
}

func plural(n int) string {
	if n == 1 {
		return ""
	}
	return "s"
}

// lessVersion compares "10.4" < "10.11" numerically.
func lessVersion(a, b string) bool {
	var a1, a2, b1, b2 int
	fmt.Sscanf(a, "%d.%d", &a1, &a2)
	fmt.Sscanf(b, "%d.%d", &b1, &b2)
	if a1 != b1 {
		return a1 < b1
	}
	return a2 < b2
}

// phpWhy says in words where a version choice came from.
func phpWhy(source string) string {
	switch source {
	case "isolated":
		return "picked in SiteMan"
	case "default":
		return "the default"
	}
	return "from " + source
}

// mariadbIntro explains which MariaDB the sites share and how to log in.
func (u *ui) mariadbIntro() string {
	st := u.st
	var b strings.Builder
	switch st.MariaDBSource {
	case "system":
		fmt.Fprintf(&b, "Every site uses Ubuntu's MariaDB %s on port %d. systemd runs it; SiteMan only creates each site's database. ", st.Settings.MariaDB, u.dbPort())
	case "siteman":
		fmt.Fprintf(&b, "Every site uses MariaDB %s, run by SiteMan on port %d. ", st.Settings.MariaDB, u.dbPort())
	default:
		b.WriteString("No MariaDB yet. Install one below (or run Setup), and every site uses it. ")
	}
	if st.DBUser != "" {
		fmt.Fprintf(&b, "Log in as %s, password %s. ", st.DBUser, st.DBPassword)
	}
	b.WriteString("A site can move to another version from its page; that version runs next to the shared one on its own port (10.4 on 3104). Nothing downloads unless you press Install.")
	return b.String()
}

func (u *ui) dbPort() int {
	for _, d := range u.st.MariaDB {
		if d.Default {
			return d.Port
		}
	}
	return 3306
}

// mariadbPowerButton stops or starts MariaDB. Ubuntu's server is switched
// with systemd (and stays that way after a restart); the ones SiteMan runs
// are switched in the daemon.
func (u *ui) mariadbPowerButton() fyne.CanvasObject {
	if u.st.Settings.MariaDB == "" {
		return nil
	}
	on := u.st.MariaDBOff
	label, title := "Stop MariaDB", "Stopping MariaDB"
	if on {
		label, title = "Start MariaDB", "Starting MariaDB"
	}
	run := func() {
		u.runLong(title, func() (string, error) {
			var out string
			if u.st.MariaDBSource == "system" || u.st.MariaDBSystem != "" {
				verb := map[bool]string{true: "enable --now", false: "disable --now"}[on]
				o, err := wslRun(true, "systemctl "+verb+" mariadb")
				out = o
				if err != nil {
					return out, err
				}
			}
			u.mu.Lock()
			c := u.client
			u.mu.Unlock()
			if c == nil {
				return out, fmt.Errorf("SiteMan isn't running in WSL")
			}
			if err := c.Do("POST", "/v1/mariadb/power", map[string]bool{"on": on}, nil); err != nil {
				return out, err
			}
			return strings.TrimSpace(out + "\n" + map[bool]string{true: "MariaDB is running.", false: "MariaDB is stopped. It stays off, even after a restart, until you press Start MariaDB."}[on]), nil
		})
	}
	b := widget.NewButton(label, func() {
		if on {
			run()
			return
		}
		dialog.ShowConfirm("Stop MariaDB?", "Your sites lose their databases until you start it again. Nothing is deleted.", func(ok bool) {
			if ok {
				run()
			}
		}, u.win)
	})
	if on {
		b.Importance = widget.HighImportance
	}
	return b
}
