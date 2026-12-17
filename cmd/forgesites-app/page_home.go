package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"runtime"
	"slices"
	"sort"
	"strings"
	"time"
	"unicode"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/layout"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	"forgesites/internal/api"
)

// mailSummary is the top of Mailpit's inbox, for the Home page.
type mailSummary struct {
	Total    int           `json:"total"`
	Unread   int           `json:"unread"`
	Messages []mailMessage `json:"messages"`
}

type mailMessage struct {
	From struct {
		Name    string `json:"Name"`
		Address string `json:"Address"`
	} `json:"From"`
	Subject string    `json:"Subject"`
	Created time.Time `json:"Created"`
	Read    bool      `json:"Read"`
}

// fetchMail asks Mailpit's API (Windows reaches WSL's localhost) for the
// newest messages. Nil when Mailpit isn't answering.
func fetchMail(m api.Mail) *mailSummary {
	if !m.Running || m.UIPort == 0 {
		return nil
	}
	c := &http.Client{Timeout: 2 * time.Second, Transport: &http.Transport{Proxy: nil}}
	resp, err := c.Get(fmt.Sprintf("http://127.0.0.1:%d/api/v1/messages?limit=3", m.UIPort))
	if err != nil {
		return nil
	}
	defer resp.Body.Close()
	var s mailSummary
	if resp.StatusCode != http.StatusOK || json.NewDecoder(resp.Body).Decode(&s) != nil {
		return nil
	}
	return &s
}

// inboxURL is Mailpit's inbox, straight to its port when something else
// holds the .test port on Windows.
func (u *ui) inboxURL() string {
	m := u.st.Mail
	if (u.webProblem != "" || m.URL == "") && m.UIPort > 0 {
		return fmt.Sprintf("http://localhost:%d", m.UIPort)
	}
	return m.URL
}

const recentKey = "recentSites"

// noteRecent puts a site at the top of the Home page's recent sites.
func (u *ui) noteRecent(site string) {
	list := u.app.Preferences().StringList(recentKey)
	list = slices.DeleteFunc(list, func(s string) bool { return s == site })
	list = append([]string{site}, list...)
	if len(list) > 20 {
		list = list[:20]
	}
	u.app.Preferences().SetStringList(recentKey, list)
}

// recentSites is the sites you used last, then the ones with errors, then
// the rest by name.
func (u *ui) recentSites(n int) []api.SiteView {
	byName := map[string]api.SiteView{}
	for _, s := range u.sites {
		byName[s.Name] = s
	}
	var out []api.SiteView
	seen := map[string]bool{}
	add := func(s api.SiteView) {
		if !seen[s.Name] && len(out) < n {
			seen[s.Name] = true
			out = append(out, s)
		}
	}
	for _, name := range u.app.Preferences().StringList(recentKey) {
		if s, ok := byName[name]; ok {
			add(s)
		}
	}
	rest := append([]api.SiteView(nil), u.sites...)
	sort.SliceStable(rest, func(i, j int) bool {
		bi := rest[i].RecentErrors > 0 || len(rest[i].Problems) > 0
		bj := rest[j].RecentErrors > 0 || len(rest[j].Problems) > 0
		if bi != bj {
			return bi
		}
		return rest[i].Name < rest[j].Name
	})
	for _, s := range rest {
		add(s)
	}
	return out
}

// greeting is "Good morning, Carlos" from the Windows user name.
func greeting(now time.Time) string {
	part := "evening"
	switch h := now.Hour(); {
	case h >= 4 && h < 12:
		part = "morning"
	case h >= 12 && h < 18:
		part = "afternoon"
	}
	name := os.Getenv("USERNAME")
	if name == "" {
		name = os.Getenv("USER")
	}
	if f := strings.FieldsFunc(name, func(r rune) bool { return r == '.' || r == '_' || r == '-' || r == ' ' }); len(f) > 0 {
		name = f[0]
	}
	if len(name) == 0 || name == "root" {
		return "Good " + part
	}
	r := []rune(name)
	r[0] = unicode.ToUpper(r[0])
	return "Good " + part + ", " + string(r)
}

// problem is one thing on the Home page that needs you.
type problem struct {
	title, detail string
	action        fyne.CanvasObject
}

func (u *ui) problems() []problem {
	var out []problem
	st := u.st
	nSites := fmt.Sprintf("%d site%s", len(u.sites), plural(len(u.sites)))
	out = append(out, u.otherWebProblems()...)
	out = append(out, u.landoProblem()...)
	if u.webProblem != "" {
		var action fyne.CanvasObject
		if b := u.stopLandoButton(); b != nil {
			action = b
		}
		out = append(out, problem{"Your browser can't reach ForgeSites", u.webProblem, action})
	}
	switch {
	case st.MariaDBSource == "":
		b := widget.NewButton("Open Services", func() { u.goTo("Services") })
		b.Importance = widget.HighImportance
		out = append(out, problem{"No MariaDB yet", "Your sites have no database server. Install one from Services or Setup.", b})
	case st.MariaDBOff:
		out = append(out, problem{"MariaDB is stopped", "Your " + nSites + " can't reach their databases until it runs.", u.mariadbPowerButton()})
	default:
		for _, d := range st.MariaDB {
			if d.Default && d.Error != "" {
				b := widget.NewButton("Open Services", func() { u.goTo("Services") })
				out = append(out, problem{"MariaDB " + d.Version + " isn't running", shorten(d.Error, 160), b})
			}
		}
	}
	for _, p := range st.Procs {
		if !p.Running && strings.HasPrefix(p.Name, "php") && p.LastErr != "" {
			b := widget.NewButton("Open PHP", func() { u.goTo("PHP") })
			out = append(out, problem{"PHP " + strings.TrimPrefix(p.Name, "php") + " isn't running", shorten(p.LastErr, 160), b})
		}
	}
	switch m := st.Mail; {
	case !st.Parts.Mail:
		// switched off on purpose
	case !m.Installed:
		b := widget.NewButtonWithIcon("Install Mailpit", theme.DownloadIcon(), func() {
			u.runLive("Installing Mailpit", false, "forgesites mail install")
		})
		b.Importance = widget.HighImportance
		out = append(out, problem{"Mailpit isn't installed", "Email from your sites fails instead of being caught.", b})
	case !m.Running:
		b := widget.NewButton("Open Mail", func() { u.goTo("Mail") })
		out = append(out, problem{"Mailpit isn't running", "Email from your sites fails until it runs.", b})
	}
	if oldHelper() {
		b := widget.NewButton("Update It", func() {
			u.runLong("Updating the .test helper", func() (string, error) {
				if err := installHelper(); err != nil {
					return "", err
				}
				return "The .test helper is now ForgeSites'. Your sites' names keep working.", nil
			})
		})
		b.Importance = widget.HighImportance
		out = append(out, problem{"Update the .test helper",
			"It works as it is, but still runs under the app's old name. Updating it gives it the ForgeSites name; Windows asks for permission once.", b})
	}
	out = append(out, u.serviceProblems()...)
	out = append(out, u.leftoverProblems()...)
	if st.LastErr != "" {
		out = append(out, problem{"ForgeSites couldn't update your sites", shorten(st.LastErr, 160), nil})
	}
	bad := 0
	for _, s := range u.sites {
		if len(s.Problems) > 0 {
			bad++
		}
	}
	if bad > 0 {
		b := widget.NewButton("Open Sites", func() { u.goTo("Sites") })
		out = append(out, problem{fmt.Sprintf("%d site%s need%s a look", bad, plural(bad), map[bool]string{true: "s", false: ""}[bad == 1]),
			"Open a site with a warning sign on the Sites page to see what's wrong.", b})
	}
	return out
}

// alert is a problem banner: a rose outline, the problem, and its fix.
func alert(p problem) fyne.CanvasObject {
	bg := canvas.NewRectangle(tint(colBad, 0x14))
	bg.StrokeColor = tint(colBad, 0xb0)
	bg.StrokeWidth = 1
	bg.CornerRadius = 8
	ring := canvas.NewCircle(nil)
	ring.StrokeColor = colBad
	ring.StrokeWidth = 2
	mark := canvas.NewText("!", colBad)
	mark.TextStyle = fyne.TextStyle{Bold: true}
	mark.TextSize = 16
	icon := container.NewCenter(container.NewGridWrap(fyne.NewSize(30, 30), container.NewStack(ring, container.NewCenter(mark))))
	title := widget.NewLabelWithStyle(p.title, fyne.TextAlignLeading, fyne.TextStyle{Bold: true})
	detail := muted(p.detail)
	text := container.NewVBox(title, detail)
	var right fyne.CanvasObject
	if p.action != nil {
		right = container.NewCenter(p.action)
	}
	return container.NewStack(bg, container.NewPadded(container.NewBorder(nil, nil, icon, right, text)))
}

// card is one service on the Home page.
func card(title, detail string, ok bool, extras ...fyne.CanvasObject) fyne.CanvasObject {
	return stateCard(title, detail, map[bool]cardState{true: cardOK, false: cardBad}[ok], extras...)
}

type cardState int

const (
	cardOK cardState = iota
	cardBad
	cardOff // switched off on purpose: grey, not red
)

// stateCard is a service card: its light, name and switch on top, a short
// detail under it, and any other control (the web server picker) below.
func stateCard(title, detail string, state cardState, extras ...fyne.CanvasObject) fyne.CanvasObject {
	bg := canvas.NewRectangle(colPanel)
	bg.StrokeColor = colBorder
	if state == cardBad {
		bg.StrokeColor = tint(colBad, 0xb0)
	}
	bg.StrokeWidth = 1
	bg.CornerRadius = 10
	name := widget.NewLabelWithStyle(title, fyne.TextAlignLeading, fyne.TextStyle{Bold: true})
	name.Truncation = fyne.TextTruncateEllipsis
	var sw fyne.CanvasObject
	foot := container.NewHBox()
	for _, e := range extras {
		if e == nil || isNilObject(e) {
			continue
		}
		if t, ok := e.(*toggle); ok {
			sw = t
		} else {
			foot.Add(e)
		}
	}
	head := container.NewBorder(nil, nil, container.NewCenter(stateDot(state)), sw, name)
	d := widget.NewLabel(detail)
	d.Importance = widget.LowImportance
	d.Wrapping = fyne.TextWrapWord
	body := container.NewVBox(head, container.New(layout.NewCustomPaddedLayout(-14, 0, 14, 0), d))
	if len(foot.Objects) > 0 {
		body.Add(foot)
	}
	return container.NewStack(bg, container.New(layout.NewCustomPaddedLayout(4, 4, 10, 8), body))
}

func (u *ui) serviceCards() fyne.CanvasObject {
	st, set := u.st, u.st.Settings
	parts := st.Parts
	var web fyne.CanvasObject
	webSwitch := newToggle(parts.Web, func(on bool) { u.pickWeb(map[bool]string{true: webCaddy, false: webOff}[on]) })
	var picker fyne.CanvasObject
	if len(st.OtherWeb) > 0 {
		picker = u.webPicker() // Apache or nginx in WSL: pick which one serves
	}
	switch choice := u.webChoice(); choice {
	case webCaddy:
		web = card("Web", fmt.Sprintf("Caddy · ports %d/%d", set.HTTPPort, set.HTTPSPort), u.webProblem == "", webSwitch, picker)
	case webOff:
		web = stateCard("Web", "Off · sites aren't served", cardOff, webSwitch, picker)
	default:
		web = stateCard("Web", choice+" (yours) · ForgeSites' sites aren't served", cardOff, webSwitch, picker)
	}

	var running, failed []string
	for _, p := range st.Procs {
		if v, ok := strings.CutPrefix(p.Name, "php"); ok {
			if p.Running {
				running = append(running, v)
			} else {
				failed = append(failed, v)
			}
		}
	}
	sort.Slice(running, func(i, j int) bool { return lessVersion(running[i], running[j]) })
	phpDetail := strings.Join(running, " · ") + " running"
	if len(running) == 0 {
		phpDetail = "No PHP running"
	}
	if len(failed) > 0 {
		phpDetail += " · " + strings.Join(failed, ", ") + " stopped"
	}
	php := card("PHP", phpDetail, len(running) > 0 && len(failed) == 0, u.partButton("php", true))
	if !parts.PHP {
		php = stateCard("PHP", "Off", cardOff, u.partButton("php", false))
	}

	dbOK, dbDetail := false, "Not installed"
	var dbExtra fyne.CanvasObject
	for _, d := range st.MariaDB {
		if !d.Default {
			continue
		}
		switch {
		case st.MariaDBOff:
			dbDetail = d.Version + " · stopped"
		case d.Ready:
			dbOK, dbDetail = true, fmt.Sprintf("%s · port %d", d.Version, d.Port)
		case d.Error != "":
			dbDetail = d.Version + " · failed"
		default:
			dbDetail = d.Version + " · starting"
		}
	}
	if pb, ok := u.mariadbPowerButton().(*widget.Button); ok {
		dbExtra = newToggle(!st.MariaDBOff, func(bool) { pb.OnTapped() })
	}
	db := card("MariaDB", dbDetail, dbOK, dbExtra)
	if st.MariaDBOff {
		db = stateCard("MariaDB", dbDetail, cardOff, dbExtra)
	}

	m := st.Mail
	mailDetail, mailOK := "Mailpit · not running", m.Running
	switch {
	case !m.Installed:
		mailDetail = "Mailpit · not installed"
	case m.Running && u.mail != nil && u.mail.Unread > 0:
		mailDetail = fmt.Sprintf("Mailpit · %d new", u.mail.Unread)
	case m.Running && u.mail != nil:
		mailDetail = fmt.Sprintf("Mailpit · %d message%s", u.mail.Total, plural(u.mail.Total))
	case m.Running:
		mailDetail = "Mailpit · running"
	}
	mail := card("Mail", mailDetail, mailOK, u.partButton("mail", true))
	if !parts.Mail {
		mail = stateCard("Mail", "Mailpit · off", cardOff, u.partButton("mail", false))
	}

	dns := card("."+set.TLD+" DNS", fmt.Sprintf("*.%s → 127.0.0.1", set.TLD), u.webProblem == "", u.partButton("dns", true))
	if !parts.DNS {
		dns = stateCard("."+set.TLD+" DNS", "Off", cardOff, u.partButton("dns", false))
	}
	cards := []fyne.CanvasObject{web, php, db, mail, dns}
	var off []string
	for _, x := range []extraService{u.redisSvc(), u.searchSvc()} {
		if x.on {
			cards = append(cards, u.serviceCard(x))
		} else {
			off = append(off, x.name)
		}
	}
	grid := container.NewGridWithColumns(5, cards...)
	if len(off) == 0 {
		return grid
	}
	more := widget.NewButton("Services", func() { u.selectedService = "redis"; u.goTo("Services") })
	more.Importance = widget.LowImportance
	also := container.NewHBox(note("Also available: "+strings.Join(off, " and ")+", off until you need them."), more)
	return container.NewVBox(grid, container.New(layout.NewCustomPaddedLayout(-6, -6, 0, 0), also))
}

// homeSite is one row of Recent sites.
func (u *ui) homeSite(s api.SiteView) fyne.CanvasObject {
	name := container.NewHBox(widget.NewLabelWithStyle(s.Name, fyne.TextAlignLeading, fyne.TextStyle{Bold: true}))
	if s.Pantheon != "" {
		name.Add(container.NewCenter(badge("PANTHEON", colAccent)))
	}
	if s.RecentErrors > 0 {
		name.Add(container.NewCenter(badge(fmt.Sprintf("%d PHP ERROR%s", s.RecentErrors, strings.ToUpper(plural(s.RecentErrors))), colBad)))
	}
	if len(s.Problems) > 0 {
		name.Add(container.NewCenter(badge("NEEDS A LOOK", colBad)))
	}
	detail := s.Domains[0] + " · PHP " + s.PHP.Version
	if b := branchName(s.Git); b != "" {
		detail += " · " + b
		if s.Git.Changed > 0 {
			detail += fmt.Sprintf(" (%d changed)", s.Git.Changed)
		}
	}
	var buttons []fyne.CanvasObject
	if s.RecentErrors > 0 {
		buttons = append(buttons, widget.NewButton("Logs", func() { u.noteRecent(s.Name); u.logWindow(s.Name) }))
	}
	buttons = append(buttons, widget.NewButton("Open", func() { u.noteRecent(s.Name); _ = openPath(s.URL) }))
	if s.Pantheon != "" {
		label := "Pull"
		if u.runningJob(s.Name) != nil {
			label = "Running..."
		}
		buttons = append(buttons, widget.NewButton(label, func() { u.noteRecent(s.Name); u.syncPick(s, "pull") }))
	}
	more := widget.NewButtonWithIcon("", theme.NavigateNextIcon(), func() {
		u.noteRecent(s.Name)
		u.selectedSite = s.Name
		u.siteFilter = ""
		if u.siteFilterEntry != nil {
			u.siteFilterEntry.SetText("")
		}
		u.goTo("Sites")
	})
	more.Importance = widget.LowImportance
	buttons = append(buttons, more)
	left := container.NewVBox(name, note(shorten(detail, 60)))
	if len(s.Problems) > 0 {
		// Say what's wrong right here, not only "needs a look".
		why := widget.NewLabel(shorten(s.Problems[0], 90))
		why.Importance = widget.DangerImportance
		why.Truncation = fyne.TextTruncateEllipsis
		left.Add(why)
	}
	return container.NewBorder(nil, nil, nil, container.NewCenter(container.NewHBox(buttons...)), left)
}

// syncPick asks which environment to pull from or push to, then shows the
// usual pull or push dialog.
func (u *ui) syncPick(s api.SiteView, verb string) {
	if j := u.runningJob(s.Name); j != nil {
		u.showJob(*j)
		return
	}
	// Push never offers live.
	usable := func(all []string) []string {
		if verb == "push" {
			return slices.DeleteFunc(slices.Clone(all), func(e string) bool { return e == "live" })
		}
		return all
	}
	envs := u.envsFor(s.Pantheon)
	fetch := len(envs) == 0
	if fetch {
		envs = []string{"dev", "test", "live"}
	}
	pick := widget.NewSelect(usable(envs), nil)
	// choose keeps what's picked if it's still there, else the one used last
	// time for this site, else live for a pull, else the first.
	choose := func() {
		opts := pick.Options
		switch {
		case pick.Selected != "" && slices.Contains(opts, pick.Selected):
		case u.pan.envSel != nil && slices.Contains(opts, u.pan.envSel[s.Name]):
			pick.SetSelected(u.pan.envSel[s.Name])
		case verb == "pull" && slices.Contains(opts, "live"):
			pick.SetSelected("live")
		case len(opts) > 0:
			pick.SetSelected(opts[0])
		}
	}
	choose()
	// The kept list is offered as it is (Hosting > Refresh Environments asks
	// again). The first time, it's fetched, and the open dialog takes the
	// answer when it comes.
	if fetch {
		u.loadEnvs(s.Pantheon, func(all []string) {
			if all == nil {
				return
			}
			pick.Options = usable(all)
			choose()
			pick.Refresh()
		})
	}
	title := map[string]string{"pull": "Pull " + s.Name + " from Pantheon", "push": "Push " + s.Name + " to Pantheon"}[verb]
	question := map[string]string{"pull": "From which environment of ", "push": "To which environment of "}[verb] + s.Pantheon + "?"
	d := dialog.NewCustomConfirm(title, "Next", "Cancel", container.NewVBox(muted(question), pick),
		func(ok bool) {
			if ok && pick.Selected != "" {
				if u.pan.envSel == nil {
					u.pan.envSel = map[string]string{}
				}
				u.pan.envSel[s.Name] = pick.Selected
				u.syncDialog(s, verb, pick.Selected)
			}
		}, u.win)
	d.Resize(fyne.NewSize(420, 200))
	d.Show()
}

// connRow is one line of Connections: a light, the name, and its state or
// the button that sets it up.
func connRow(name string, ok bool, state string, action fyne.CanvasObject) fyne.CanvasObject {
	left := container.NewHBox(dot(ok), widget.NewLabel(name))
	var right fyne.CanvasObject = note(shorten(state, 26))
	if action != nil {
		right = action
	}
	return container.NewBorder(nil, nil, left, container.NewCenter(right))
}

func (u *ui) connections() fyne.CanvasObject {
	goTo := func(label, page string) fyne.CanvasObject {
		b := widget.NewButton(label, func() { u.goTo(page) })
		b.Importance = widget.LowImportance
		return b
	}
	var rows []fyne.CanvasObject

	switch ps := u.pan.status; {
	case ps == nil && u.pan.err == "":
		u.loadPantheon()
		rows = append(rows, connRow("Pantheon", false, "checking...", nil))
	case ps == nil:
		rows = append(rows, connRow("Pantheon", false, "", goTo("Check", "Pantheon")))
	case !ps.Installed:
		rows = append(rows, connRow("Pantheon", false, "", goTo("Set Up", "Pantheon")))
	case !ps.LoggedIn:
		rows = append(rows, connRow("Pantheon", false, "", goTo("Log In", "Pantheon")))
	default:
		rows = append(rows, connRow("Pantheon", true, ps.Email, nil))
	}

	switch as := u.ai.status; {
	case as == nil && u.ai.err == "":
		u.loadAI()
		rows = append(rows, connRow("Claude Code", false, "checking...", nil))
	case as == nil || !as.Installed:
		rows = append(rows, connRow("Claude Code", false, "", goTo("Set Up", "AI")))
	case !as.Connected:
		rows = append(rows, connRow("Claude Code", false, "", goTo("Connect", "AI")))
	default:
		rows = append(rows, connRow("Claude Code", true, "connected", nil))
	}

	if found, on := desktopState(); found || runtime.GOOS == "windows" {
		switch {
		case on:
			rows = append(rows, connRow("Claude Desktop", true, "connected", nil))
		case !found:
			rows = append(rows, connRow("Claude Desktop", false, "not installed", nil))
		default:
			b := widget.NewButton("Connect", func() {
				if err := setDesktop(true); err != nil {
					dialog.ShowError(err, u.win)
					return
				}
				dialog.ShowInformation("Claude Desktop", "ForgeSites is added. Quit Claude Desktop from its tray icon and open it again to load ForgeSites' tools.", u.win)
				u.redraw()
			})
			b.Importance = widget.LowImportance
			rows = append(rows, connRow("Claude Desktop", false, "", b))
		}
	}

	switch ns := u.node.status; {
	case ns == nil && u.node.err == "":
		u.loadNode()
		rows = append(rows, connRow("Node (nvm)", false, "checking...", nil))
	case ns == nil || !ns.NVM:
		rows = append(rows, connRow("Node (nvm)", false, "", goTo("Set Up", "Node")))
	case ns.Default == "":
		rows = append(rows, connRow("Node (nvm)", false, "", goTo("Install", "Node")))
	default:
		rows = append(rows, connRow("Node (nvm)", true, "default "+strings.TrimPrefix(ns.Default, "v"), nil))
	}
	for _, sh := range u.st.Shares {
		sh := sh
		b := widget.NewButton("Stop", func() { u.call("DELETE", "/v1/sites/"+sh.Site+"/share", nil) })
		b.Importance = widget.LowImportance
		open := widget.NewButton("Link", func() { u.showShared(sh) })
		open.Importance = widget.LowImportance
		rows = append(rows, container.NewBorder(nil, nil, container.NewHBox(dot(true), widget.NewLabel("Sharing "+shorten(sh.Site, 16))),
			container.NewHBox(open, b)))
	}
	return group(rows...)
}

func (u *ui) latestMail() fyne.CanvasObject {
	m := u.mail
	if m == nil || len(m.Messages) == 0 {
		text := "No mail yet. Email your sites send shows up here."
		if !u.st.Mail.Running {
			text = "Mailpit isn't running."
		}
		return group(muted(text))
	}
	var rows []fyne.CanvasObject
	for _, msg := range m.Messages {
		subject := msg.Subject
		if subject == "" {
			subject = "(no subject)"
		}
		from := msg.From.Name
		if from == "" {
			from = msg.From.Address
		}
		title := widget.NewLabelWithStyle(shorten(subject, 40), fyne.TextAlignLeading, fyne.TextStyle{Bold: !msg.Read})
		rows = append(rows, container.NewVBox(title, note(shorten(from, 26)+" · "+ago(msg.Created))))
	}
	return group(rows...)
}

// ago is "4 min ago", "2 hours ago", "3 days ago".
func ago(t time.Time) string {
	d := time.Since(t)
	switch {
	case t.IsZero():
		return ""
	case d < time.Minute:
		return "just now"
	case d < time.Hour:
		return fmt.Sprintf("%d min ago", int(d.Minutes()))
	case d < 48*time.Hour:
		h := int(d.Hours())
		return fmt.Sprintf("%d hour%s ago", h, plural(h))
	}
	days := int(d.Hours() / 24)
	return fmt.Sprintf("%d days ago", days)
}

// sideBySide lays out two objects with the first taking frac of the width.
type sideBySide struct{ frac float32 }

func (l sideBySide) Layout(objs []fyne.CanvasObject, size fyne.Size) {
	gap := theme.Padding() * 4
	w := (size.Width - gap) * l.frac
	objs[0].Move(fyne.NewPos(0, 0))
	objs[0].Resize(fyne.NewSize(w, objs[0].MinSize().Height))
	objs[1].Move(fyne.NewPos(w+gap, 0))
	objs[1].Resize(fyne.NewSize(size.Width-w-gap, objs[1].MinSize().Height))
}

func (l sideBySide) MinSize(objs []fyne.CanvasObject) fyne.Size {
	a, b := objs[0].MinSize(), objs[1].MinSize()
	return fyne.NewSize(a.Width+b.Width+theme.Padding()*4, max(a.Height, b.Height))
}

// heading is a section title with an optional control on the right.
func heading(title string, right fyne.CanvasObject) fyne.CanvasObject {
	h := widget.NewLabelWithStyle(title, fyne.TextAlignLeading, fyne.TextStyle{Bold: true})
	if right == nil {
		return h
	}
	return container.NewBorder(nil, nil, h, right)
}

// homePage is the first screen: what needs you, the services at a glance,
// the sites you use most, your connections and the newest mail.
func (u *ui) homePage() fyne.CanvasObject {
	if !u.connected() {
		return u.notConnected(greeting(time.Now()))
	}
	probs := u.problems()
	sub := fmt.Sprintf("%d site%s", len(u.sites), plural(len(u.sites)))
	if n := len(probs); n > 0 {
		sub += fmt.Sprintf(" · %d thing%s need%s attention", n, plural(n), map[bool]string{true: "s", false: ""}[n == 1])
	} else if u.allOn() {
		sub += " · everything is running"
	}

	search := widget.NewButtonWithIcon("Search   Ctrl+K", theme.SearchIcon(), u.palette)
	search.Importance = widget.LowImportance
	add := widget.NewButtonWithIcon("Add Site", theme.ContentAddIcon(), u.addSite)
	add.Importance = widget.HighImportance

	var body []fyne.CanvasObject
	if r := u.update; r != nil {
		b := widget.NewButton("Update", func() { u.updateNow(r) })
		b.Importance = widget.HighImportance
		body = append(body, group(row("ForgeSites "+r.Version+" is available", "You have "+api.Version+". Updating takes a minute and keeps your sites running.", b)))
	}
	for _, p := range probs {
		body = append(body, alert(p))
	}
	body = append(body, u.serviceCards())

	var siteRows []fyne.CanvasObject
	for _, s := range u.recentSites(5) {
		siteRows = append(siteRows, u.homeSite(s))
	}
	if len(siteRows) == 0 {
		siteRows = append(siteRows, muted("No sites yet. Put a project in "+strings.Join(u.st.Settings.ScanFolders, ", ")+", or press Add Site."))
	}
	allSites := widget.NewButton(fmt.Sprintf("All %d", len(u.sites)), func() { u.goTo("Sites") })
	allSites.Importance = widget.LowImportance
	left := container.NewVBox(heading("Recent sites", allSites), group(siteRows...))

	mailBtn := widget.NewButton("Inbox", func() { _ = openPath(u.inboxURL()) })
	mailBtn.Importance = widget.LowImportance
	if !u.st.Mail.Running {
		mailBtn.Hide()
	}
	right := container.NewVBox(heading("Connections", nil), u.connections(), heading("Latest mail", mailBtn), u.latestMail())
	body = append(body, container.New(sideBySide{0.6}, left, right))

	return pageLayout(greeting(time.Now()), sub, container.NewHBox(search, u.allButton(), add), body...)
}
