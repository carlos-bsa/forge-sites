package main

// The window's frame since the redesign (0.20): a slim icon rail with five
// places (Home, Sites, Services, Hosting, Settings) and shortcuts at its
// foot; Services and Settings show a short list on the left and the picked
// item's details beside it. The pages themselves still come from u.pages, so
// goTo("PHP") and the like keep working: goTo finds the place a page lives in.

import (
	"fmt"
	"image/color"
	"strings"
	"sync"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/driver/desktop"
	"fyne.io/fyne/v2/layout"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	"forgesites/internal/api"
)

// place is one item of the rail.
type place struct {
	name, icon string
	pages      []string // the u.pages that live here; the first is its own
}

var places = []place{
	{"Home", "home", []string{"Home"}},
	{"Sites", "sites", []string{"Sites"}},
	{"Services", "services", []string{"Services", "PHP", "Mail", "Node"}},
	{"Hosting", "hosting", []string{"Pantheon", "WP Engine"}},
	{"Settings", "settings", []string{"General", "Setup", "AI", "About"}},
}

// placeOf is the rail item a page belongs to.
func placeOf(pageName string) place {
	for _, p := range places {
		for _, n := range p.pages {
			if n == pageName {
				return p
			}
		}
	}
	return places[0]
}

// serviceOfPage is the Services list item that shows a page.
var serviceOfPage = map[string]string{"PHP": "php", "Mail": "mail", "Node": "node"}

// goTo opens a page by its name (Home, Sites, PHP, Pantheon, Setup...).
func (u *ui) goTo(name string) {
	if svc, ok := serviceOfPage[name]; ok {
		u.selectedService = svc
		name = "Services"
	}
	u.show(u.pageIndex(name))
}

// shell is the window's content: the rail and the current place.
func (u *ui) shell() fyne.CanvasObject {
	u.rail = container.NewStack()
	u.drawRail()
	return container.NewBorder(nil, nil, u.rail, nil, u.content)
}

// drawRail redraws the rail with the current place marked.
func (u *ui) drawRail() {
	if u.rail == nil {
		return
	}
	cur := placeOf(u.pages[u.current].name).name
	top := container.NewVBox(railLogo(), gap(10))
	for _, p := range places {
		p := p
		top.Add(railItem(p.icon, p.name, p.name == cur, func() { u.goTo(p.pages[0]) }))
	}
	bottom := container.NewVBox(
		railItem("mail", "Inbox", false, func() {
			if u.st.Mail.Running {
				_ = openPath(u.inboxURL())
				return
			}
			u.goTo("Mail")
		}),
		railItem("database", "Adminer", false, func() {
			if u.st.Adminer != "" {
				_ = openPath(u.st.Adminer)
				return
			}
			u.selectedService = "mariadb"
			u.goTo("Services")
		}),
		railItem("search", "Search", false, u.palette),
		container.NewCenter(faintText(api.Version, 10)),
		gap(6),
	)
	bg := canvas.NewRectangle(colRail)
	edge := canvas.NewRectangle(colBorder)
	edge.SetMinSize(fyne.NewSize(1, 1))
	body := container.NewBorder(nil, nil, nil, edge,
		container.New(layout.NewCustomPaddedLayout(10, 6, 8, 8), container.NewBorder(top, bottom, nil, nil)))
	u.rail.Objects = []fyne.CanvasObject{bg, body}
	u.rail.Refresh()
}

// railLogo is ForgeSites' gold mark at the top of the rail.
func railLogo() fyne.CanvasObject {
	bg := canvas.NewRectangle(colGold)
	bg.CornerRadius = 9
	s := canvas.NewText("F", colBackground)
	s.TextSize = 16
	s.TextStyle = fyne.TextStyle{Bold: true}
	return container.NewCenter(container.NewGridWrap(fyne.NewSize(34, 34), container.NewStack(bg, container.NewCenter(s))))
}

// railItem is an icon with its name under it.
func railItem(icon, label string, active bool, tap func()) fyne.CanvasObject {
	c := colMuted
	if active {
		c = colAccent
	}
	img := canvas.NewImageFromResource(svgIcon(icon, c))
	img.FillMode = canvas.ImageFillContain
	img.SetMinSize(fyne.NewSize(20, 20))
	t := canvas.NewText(label, c)
	t.TextSize = 10.5
	t.TextStyle = fyne.TextStyle{Bold: true}
	t.Alignment = fyne.TextAlignCenter
	inner := container.New(layout.NewCustomPaddedLayout(8, 7, 2, 2), container.NewVBox(container.NewCenter(img), t))
	box := newTapBox(container.NewGridWrap(fyne.NewSize(58, 52), inner), tap)
	box.selected = active
	return box
}

func faintText(s string, size float32) *canvas.Text {
	t := canvas.NewText(s, colFaint)
	t.TextSize = size
	return t
}

func gap(h float32) fyne.CanvasObject {
	r := canvas.NewRectangle(color.Transparent)
	r.SetMinSize(fyne.NewSize(1, h))
	return r
}

// listAndDetail is a place with a list on the left (fixed width, on a
// panel with an edge) and the picked item's details on the right.
func listAndDetail(title string, right fyne.CanvasObject, items []fyne.CanvasObject, detail fyne.CanvasObject) fyne.CanvasObject {
	head := widget.NewLabelWithStyle(title, fyne.TextAlignLeading, fyne.TextStyle{Bold: true})
	var top fyne.CanvasObject = head
	if right != nil {
		top = container.NewBorder(nil, nil, head, right)
	}
	return container.New(&fixedSide{width: 250}, sidePanel(container.NewVBox(top, gap(4)), container.NewVScroll(container.NewVBox(items...))), detail)
}

// sidePanel is the left column of a place: a darker panel with an edge,
// a header and a body filling the rest.
func sidePanel(top, body fyne.CanvasObject) fyne.CanvasObject {
	inner := container.New(layout.NewCustomPaddedLayout(14, 10, 8, 8), container.NewBorder(top, nil, nil, nil, body))
	edge := canvas.NewRectangle(colBorder)
	edge.SetMinSize(fyne.NewSize(1, 1))
	return container.NewStack(canvas.NewRectangle(colPanel), container.NewBorder(nil, nil, nil, edge, inner))
}

// fixedSide gives the first object a fixed width and the second the rest,
// with no gap (the list's edge draws the line between them).
type fixedSide struct{ width float32 }

func (l *fixedSide) Layout(objs []fyne.CanvasObject, size fyne.Size) {
	objs[0].Move(fyne.NewPos(0, 0))
	objs[0].Resize(fyne.NewSize(l.width, size.Height))
	objs[1].Move(fyne.NewPos(l.width, 0))
	objs[1].Resize(fyne.NewSize(size.Width-l.width, size.Height))
}

func (l *fixedSide) MinSize(objs []fyne.CanvasObject) fyne.Size {
	r := objs[1].MinSize()
	return fyne.NewSize(l.width+r.Width, max(objs[0].MinSize().Height, r.Height))
}

// groupLabel is a small caps heading inside a list.
func groupLabel(s string) fyne.CanvasObject {
	t := canvas.NewText(strings.ToUpper(s), colFaint)
	t.TextSize = 10.5
	t.TextStyle = fyne.TextStyle{Bold: true}
	return container.New(layout.NewCustomPaddedLayout(12, 2, 10, 0), t)
}

// listItem is one row of a list: a light and a name, a short detail under.
func listItem(state cardState, name, detail string, selected bool, tap func()) fyne.CanvasObject {
	n := canvas.NewText(name, theme.Color(theme.ColorNameForeground))
	n.TextSize = 13.5
	n.TextStyle = fyne.TextStyle{Bold: true}
	d := canvas.NewText(detail, colMuted)
	d.TextSize = 12
	dotBox := container.New(layout.NewCustomPaddedLayout(0, 0, 0, 8), container.NewCenter(stateDot(state)))
	top := container.NewBorder(nil, nil, dotBox, nil, n)
	under := container.NewBorder(nil, nil, container.NewGridWrap(fyne.NewSize(16, 1)), nil, d)
	body := container.NewVBox(top, under)
	b := newTapBox(container.New(layout.NewCustomPaddedLayout(7, 7, 10, 8), body), tap)
	b.selected = selected
	return b
}

// navItem is a Settings list row: an icon and a name.
func navItem(icon, name string, selected bool, tap func()) fyne.CanvasObject {
	c := colMuted
	if selected {
		c = colAccent
	}
	img := canvas.NewImageFromResource(svgIcon(icon, c))
	img.SetMinSize(fyne.NewSize(16, 16))
	l := widget.NewLabel(name)
	if !selected {
		l.Importance = widget.LowImportance
	}
	b := newTapBox(container.New(layout.NewCustomPaddedLayout(0, 0, 10, 4), container.NewHBox(container.NewCenter(img), l)), tap)
	b.selected = selected
	return b
}

// stateDot is a status light: teal fine, rose broken, grey off.
func stateDot(s cardState) fyne.CanvasObject {
	c := canvas.NewCircle(colGood)
	switch s {
	case cardBad:
		c.FillColor = colBad
	case cardOff:
		c.FillColor = colFaint
	}
	return container.NewGridWrap(fyne.NewSize(8, 8), c)
}

// detailPane pads a place's detail side.
func detailPane(o fyne.CanvasObject) fyne.CanvasObject {
	return container.New(layout.NewCustomPaddedLayout(8, 8, 16, 16), o)
}

// servicesPlace is Services: Web, DNS, PHP, MariaDB, Mail, Redis,
// Elasticsearch and Node in a list, the picked one beside it.
func (u *ui) servicesPage() fyne.CanvasObject {
	if !u.connected() {
		return u.notConnected("Services")
	}
	if u.selectedService == "" {
		u.selectedService = "web"
	}
	type item struct {
		key, name, detail string
		state             cardState
	}
	set := u.st.Settings
	web := item{"web", "Web", fmt.Sprintf("Caddy · %d/%d", set.HTTPPort, set.HTTPSPort), cardOK}
	switch c := u.webChoice(); {
	case c == webOff:
		web.detail, web.state = "Off", cardOff
	case c != webCaddy:
		web.detail, web.state = c+" (yours)", cardOff
	case u.webProblem != "":
		web.state = cardBad
	}
	dns := item{"dns", "." + set.TLD + " DNS", "Every ." + set.TLD + " name", cardOK}
	if !u.st.Parts.DNS {
		dns.detail, dns.state = "Off", cardOff
	}
	var php []string
	phpState := cardOK
	for _, p := range u.st.Procs {
		if v, ok := strings.CutPrefix(p.Name, "php"); ok {
			php = append(php, v)
			if !p.Running {
				phpState = cardBad
			}
		}
	}
	phpItem := item{"php", "PHP", strings.Join(php, ", "), phpState}
	if !u.st.Parts.PHP {
		phpItem.detail, phpItem.state = "Off", cardOff
	}
	db := item{"mariadb", "MariaDB", "Not running", cardBad}
	for _, d := range u.st.MariaDB {
		if d.Default {
			switch {
			case u.st.MariaDBOff:
				db.detail, db.state = d.Version+" · stopped", cardOff
			case d.Ready:
				db.detail, db.state = fmt.Sprintf("%s · %d", d.Version, d.Port), cardOK
			default:
				db.detail = d.Version + " · starting"
			}
		}
	}
	mail := item{"mail", "Mail", "Mailpit", cardOK}
	switch {
	case !u.st.Parts.Mail:
		mail.detail, mail.state = "Off", cardOff
	case !u.st.Mail.Running:
		mail.state = cardBad
	case u.mail != nil && u.mail.Unread > 0:
		mail.detail = fmt.Sprintf("Mailpit · %d new", u.mail.Unread)
	}
	var extras []item
	for _, x := range []extraService{u.redisSvc(), u.searchSvc()} {
		d, st := x.state()
		extras = append(extras, item{x.key, x.name, d, st})
	}
	node := item{"node", "Node", "Through nvm", cardOK}

	var rows []fyne.CanvasObject
	add := func(label string, items ...item) {
		rows = append(rows, groupLabel(label))
		for _, it := range items {
			it := it
			rows = append(rows, listItem(it.state, it.name, it.detail, it.key == u.selectedService, func() {
				u.selectedService = it.key
				u.redraw()
			}))
		}
	}
	add("Core", web, phpItem, db, mail, dns)
	add("Optional", extras...)
	add("Tools", node)

	var detail fyne.CanvasObject
	switch u.selectedService {
	case "php":
		detail = u.phpPage()
	case "mail":
		detail = u.mailPage()
	case "node":
		detail = u.nodePage()
	default:
		detail = u.serviceDetail(u.selectedService)
	}
	var top fyne.CanvasObject
	if !u.allOn() {
		top = u.allButton()
	}
	return listAndDetail("Services", top, rows, detailPane(detail))
}

// settingsPlace is Settings: General, Setup, AI and About.
func (u *ui) settingsPlace(current string) fyne.CanvasObject {
	items := []struct{ icon, page, label string }{
		{"settings", "General", "General"},
		{"power", "Setup", "Setup and repair"},
		{"ai", "AI", "AI assistants"},
		{"info", "About", "About and updates"},
	}
	var rows []fyne.CanvasObject
	for _, it := range items {
		it := it
		rows = append(rows, navItem(it.icon, it.label, it.page == current, func() { u.goTo(it.page) }))
	}
	return listAndDetail("Settings", nil, rows, detailPane(u.pages[u.current].build()))
}

// hostingPlace is Hosting: Pantheon and WP Engine.
func (u *ui) hostingPlace(current string) fyne.CanvasObject {
	pan := item2{"Pantheon", "Not checked yet", cardOff}
	if st := u.pan.status; st != nil {
		switch {
		case !st.Installed:
			pan.detail = "Terminus not installed"
		case !st.LoggedIn:
			pan.detail = "Not logged in"
		default:
			pan.detail, pan.state = "Logged in", cardOK
		}
	}
	n := 0
	for _, s := range u.sites {
		n += len(s.WPEngine)
	}
	wpe := item2{"WP Engine", "Pull only · no installs linked", cardOff}
	if n > 0 {
		wpe.detail, wpe.state = fmt.Sprintf("Pull only · %d install%s", n, plural(n)), cardOK
	}
	var rows []fyne.CanvasObject
	for _, it := range []item2{pan, wpe} {
		it := it
		rows = append(rows, listItem(it.state, it.name, it.detail, it.name == current, func() { u.goTo(it.name) }))
	}
	return listAndDetail("Hosting", nil, rows, detailPane(u.pages[u.current].build()))
}

type item2 struct {
	name, detail string
	state        cardState
}

// ----- icons -----

// Icon outlines (24×24, drawn with a 2px stroke), the same set as the
// design file. svgIcon colours them, since Fyne only recolours fills.
var iconPaths = map[string]string{
	"home":     `<path d="M3 10.5 12 3l9 7.5"/><path d="M5 9.5V21h14V9.5"/>`,
	"sites":    `<circle cx="12" cy="12" r="9"/><path d="M3 12h18"/><path d="M12 3a14 14 0 0 1 0 18a14 14 0 0 1 0-18"/>`,
	"services": `<path d="m12 3 9 5-9 5-9-5 9-5z"/><path d="m3 13 9 5 9-5"/>`,
	"hosting":  `<path d="M7 18a4.5 4.5 0 0 1-.5-9A6 6 0 0 1 18 9.5a4 4 0 0 1-.5 8.5z"/>`,
	"settings": `<path d="M4 6h10M18 6h2M4 12h4M12 12h8M4 18h12"/><circle cx="16" cy="6" r="2"/><circle cx="10" cy="12" r="2"/><circle cx="18" cy="18" r="2"/>`,
	"mail":     `<rect x="3" y="5" width="18" height="14" rx="2"/><path d="m3 7 9 6 9-6"/>`,
	"database": `<ellipse cx="12" cy="5" rx="8" ry="3"/><path d="M4 5v14c0 1.7 3.6 3 8 3s8-1.3 8-3V5"/><path d="M4 12c0 1.7 3.6 3 8 3s8-1.3 8-3"/>`,
	"search":   `<circle cx="11" cy="11" r="7"/><path d="m20 20-4-4"/>`,
	"power":    `<path d="M12 3v8"/><path d="M6.3 6.3a8 8 0 1 0 11.4 0"/>`,
	"ai":       `<path d="M12 3l2 6 6 2-6 2-2 6-2-6-6-2 6-2z"/>`,
	"info":     `<circle cx="12" cy="12" r="9"/><path d="M12 11v6M12 7.5v.5"/>`,
	"download": `<path d="M12 4v11"/><path d="m7 10 5 5 5-5"/><path d="M5 20h14"/>`,
	"open":     `<path d="M14 4h6v6"/><path d="M20 4 10 14"/><path d="M18 14v6H4V6h6"/>`,
	"plus":     `<path d="M12 5v14M5 12h14"/>`,
	"share":    `<circle cx="18" cy="5" r="2.5"/><circle cx="6" cy="12" r="2.5"/><circle cx="18" cy="19" r="2.5"/><path d="m8.2 10.8 7.6-4.4M8.2 13.2l7.6 4.4"/>`,
}

var (
	iconMu    sync.Mutex
	iconCache = map[string]fyne.Resource{}
)

func svgIcon(name string, c color.NRGBA) fyne.Resource {
	hex := fmt.Sprintf("#%02x%02x%02x", c.R, c.G, c.B)
	key := name + hex
	iconMu.Lock()
	defer iconMu.Unlock()
	if r, ok := iconCache[key]; ok {
		return r
	}
	svg := `<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="` + hex +
		`" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">` + iconPaths[name] + `</svg>`
	r := fyne.NewStaticResource(name+"-"+hex[1:]+".svg", []byte(svg))
	iconCache[key] = r
	return r
}

// ----- tapBox: a clickable area with hover and selected backgrounds -----

type tapBox struct {
	widget.BaseWidget
	content           fyne.CanvasObject
	bg                *canvas.Rectangle
	onTap             func()
	selected, hovered bool
}

func newTapBox(content fyne.CanvasObject, tap func()) *tapBox {
	b := &tapBox{content: content, onTap: tap, bg: canvas.NewRectangle(color.Transparent)}
	b.bg.CornerRadius = 8
	b.ExtendBaseWidget(b)
	return b
}

func (b *tapBox) CreateRenderer() fyne.WidgetRenderer {
	b.paint()
	return widget.NewSimpleRenderer(container.NewStack(b.bg, b.content))
}

func (b *tapBox) paint() {
	switch {
	case b.selected:
		b.bg.FillColor = colSelected
	case b.hovered:
		b.bg.FillColor = colHover
	default:
		b.bg.FillColor = color.Transparent
	}
	b.bg.Refresh()
}

func (b *tapBox) Tapped(*fyne.PointEvent) {
	if b.onTap != nil {
		b.onTap()
	}
}
func (b *tapBox) MouseIn(*desktop.MouseEvent)    { b.hovered = true; b.paint() }
func (b *tapBox) MouseMoved(*desktop.MouseEvent) {}
func (b *tapBox) MouseOut()                      { b.hovered = false; b.paint() }
func (b *tapBox) Cursor() desktop.Cursor         { return desktop.PointerCursor }

// ----- toggle: an on/off switch -----

// toggle is the switch that replaced Turn On / Turn Off buttons.
type toggle struct {
	widget.BaseWidget
	on        bool
	disabled  bool
	onChanged func(bool)
}

func newToggle(on bool, changed func(bool)) *toggle {
	t := &toggle{on: on, onChanged: changed}
	t.ExtendBaseWidget(t)
	return t
}

func (t *toggle) Tapped(*fyne.PointEvent) {
	if t.disabled {
		return
	}
	t.on = !t.on
	t.Refresh()
	if t.onChanged != nil {
		t.onChanged(t.on)
	}
}
func (t *toggle) Cursor() desktop.Cursor { return desktop.PointerCursor }

func (t *toggle) CreateRenderer() fyne.WidgetRenderer {
	r := &toggleRenderer{t: t, track: canvas.NewRectangle(colGold), knob: canvas.NewCircle(colBackground)}
	r.track.CornerRadius = 10
	r.Refresh()
	return r
}

type toggleRenderer struct {
	t     *toggle
	track *canvas.Rectangle
	knob  *canvas.Circle
}

const toggleW, toggleH = 36, 20

func (r *toggleRenderer) Layout(size fyne.Size) {
	y := (size.Height - toggleH) / 2
	x := size.Width - toggleW
	r.track.Move(fyne.NewPos(x, y))
	r.track.Resize(fyne.NewSize(toggleW, toggleH))
	k := float32(toggleH - 6)
	kx := x + 3
	if r.t.on {
		kx = x + toggleW - 3 - k
	}
	r.knob.Move(fyne.NewPos(kx, y+3))
	r.knob.Resize(fyne.NewSize(k, k))
}
func (r *toggleRenderer) MinSize() fyne.Size { return fyne.NewSize(toggleW, toggleH+8) }
func (r *toggleRenderer) Refresh() {
	if r.t.on {
		r.track.FillColor, r.track.StrokeWidth = colGold, 0
		r.knob.FillColor = colBackground
	} else {
		r.track.FillColor, r.track.StrokeColor, r.track.StrokeWidth = colHover, colBorderStrong, 1
		r.knob.FillColor = colMuted
	}
	if r.t.disabled {
		r.knob.FillColor = colFaint
	}
	r.Layout(r.t.Size())
	r.track.Refresh()
	r.knob.Refresh()
}
func (r *toggleRenderer) Objects() []fyne.CanvasObject { return []fyne.CanvasObject{r.track, r.knob} }
func (r *toggleRenderer) Destroy()                     {}

// ----- the command palette (Ctrl+K) -----

type command struct {
	label, hint string
	run         func()
}

// commands is everything the palette can do: go to a place, open or pull a
// site, start or stop parts, add a site.
func (u *ui) commands() []command {
	var cmds []command
	for _, s := range u.recentSites(len(u.sites)) {
		s := s
		if len(s.Domains) > 0 && u.served() {
			cmds = append(cmds, command{"Open " + s.Domains[0], "Site", func() { u.noteRecent(s.Name); _ = openPath(s.URL) }})
		}
		cmds = append(cmds, command{"Show " + s.Name, "Site", func() { u.selectedSite = s.Name; u.goTo("Sites") }})
		if s.Pantheon != "" {
			cmds = append(cmds, command{"Pull " + s.Name + " from Pantheon", "Action", func() { u.noteRecent(s.Name); u.syncPick(s, "pull") }})
		}
		for _, w := range s.WPEngine {
			inst := w.Install
			cmds = append(cmds, command{"Pull " + s.Name + " from WP Engine (" + inst + ")", "Action", func() { u.noteRecent(s.Name); u.wpePullDialog(s, inst) }})
		}
		if s.Kind != "node" {
			cmds = append(cmds, command{"Code: open " + s.Name + " in your editor", "Action", func() { u.noteRecent(s.Name); u.openCode(s.Path) }})
		}
	}
	cmds = append(cmds, command{"Add a site", "Action", u.addSite})
	if u.allOn() {
		cmds = append(cmds, command{"Stop all", "Action", func() { u.setAll(false) }})
	} else {
		cmds = append(cmds, command{"Start all", "Action", func() { u.setAll(true) }})
	}
	if u.st.Mail.Running {
		cmds = append(cmds, command{"Open the mail inbox", "Action", func() { _ = openPath(u.inboxURL()) }})
	}
	if u.st.Adminer != "" {
		cmds = append(cmds, command{"Open Adminer", "Action", func() { _ = openPath(u.st.Adminer) }})
	}
	for _, p := range []struct{ page, label string }{
		{"Home", "Home"}, {"Sites", "Sites"}, {"Services", "Services"}, {"PHP", "PHP versions"}, {"Mail", "Mail"},
		{"Node", "Node"}, {"Pantheon", "Hosting: Pantheon"}, {"WP Engine", "Hosting: WP Engine"}, {"General", "Settings"}, {"Setup", "Setup and repair"},
		{"AI", "AI assistants"}, {"About", "About and updates"},
	} {
		p := p
		cmds = append(cmds, command{p.label, "Go to", func() { u.goTo(p.page) }})
	}
	for _, x := range []struct{ key, label string }{{"web", "Web server"}, {"mariadb", "MariaDB"}, {"dns", "." + u.st.Settings.TLD + " DNS"}, {"redis", "Redis"}, {"search", "Elasticsearch"}} {
		x := x
		cmds = append(cmds, command{x.label, "Go to", func() { u.selectedService = x.key; u.goTo("Services") }})
	}
	return cmds
}

// setAll is Start All / Stop All without the confirmation.
func (u *ui) setAll(on bool) {
	all := map[string]bool{}
	for _, p := range partList {
		if !on || !p.optional {
			all[p.key] = on
		}
	}
	if on && u.webChoice() != webCaddy && u.webChoice() != webOff {
		u.pickWeb(webCaddy)
	}
	u.setParts(all, nil)
}

// filterCommands keeps the commands whose label has every word of q.
func filterCommands(cmds []command, q string) []command {
	words := strings.Fields(strings.ToLower(q))
	var out []command
	for _, c := range cmds {
		hay := strings.ToLower(c.label + " " + c.hint)
		ok := true
		for _, w := range words {
			if !strings.Contains(hay, w) {
				ok = false
				break
			}
		}
		if ok {
			out = append(out, c)
		}
	}
	return out
}

// palette opens the search box: type, then Enter runs the first match.
func (u *ui) palette() {
	if u.paletteOpen {
		return
	}
	all := u.commands()
	shown := all
	entry := newEscEntry()
	entry.SetPlaceHolder("Search sites, services and actions")
	var pop *widget.PopUp
	close := func() {
		u.paletteOpen = false
		if pop != nil {
			pop.Hide()
		}
	}
	run := func(c command) {
		close()
		c.run()
	}
	list := widget.NewList(
		func() int { return len(shown) },
		func() fyne.CanvasObject {
			return container.NewBorder(nil, nil, nil, note("hint"), widget.NewLabel("command"))
		},
		func(i widget.ListItemID, o fyne.CanvasObject) {
			b := o.(*fyne.Container)
			b.Objects[0].(*widget.Label).SetText(shown[i].label)
			b.Objects[1].(*widget.Label).SetText(shown[i].hint)
		},
	)
	list.HideSeparators = true
	list.OnSelected = func(i widget.ListItemID) { run(shown[i]) }
	entry.OnChanged = func(q string) {
		shown = filterCommands(all, q)
		list.UnselectAll()
		list.Refresh()
		list.ScrollToTop()
	}
	entry.OnSubmitted = func(string) {
		if len(shown) > 0 {
			run(shown[0])
		}
	}
	entry.onEsc = close
	esc := widget.NewButton("Esc", close)
	esc.Importance = widget.LowImportance
	head := container.NewBorder(nil, nil, nil, esc, entry)
	foot := faintText("Type to search · Enter runs the first · Esc closes", 11)
	body := container.NewBorder(head, container.NewPadded(foot), nil, nil, list)
	bg := canvas.NewRectangle(colPanel)
	bg.StrokeColor = colBorderStrong
	bg.StrokeWidth = 1
	bg.CornerRadius = 12
	box := container.NewStack(bg, container.NewPadded(body))
	pop = widget.NewModalPopUp(box, u.win.Canvas())
	size := fyne.NewSize(620, 420)
	pop.Resize(size)
	ws := u.win.Canvas().Size()
	pop.Move(fyne.NewPos((ws.Width-size.Width)/2, 90))
	u.paletteOpen = true
	pop.Show()
	u.win.Canvas().Focus(entry)
	u.paletteEsc = close
}

// escEntry is an entry that calls onEsc when Escape is pressed in it.
type escEntry struct {
	widget.Entry
	onEsc func()
}

func newEscEntry() *escEntry {
	e := &escEntry{}
	e.ExtendBaseWidget(e)
	return e
}

func (e *escEntry) TypedKey(k *fyne.KeyEvent) {
	if k.Name == fyne.KeyEscape && e.onEsc != nil {
		e.onEsc()
		return
	}
	e.Entry.TypedKey(k)
}
