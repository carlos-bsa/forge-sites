// Command forgesites-app is ForgeSites' Windows control panel. Sites, PHP,
// MariaDB and the web server all run in WSL; this app talks to the daemon's
// local API (WSL forwards 127.0.0.1) and sets up the Windows side.
package main

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/app"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/driver/desktop"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	"forgesites/internal/api"
	"forgesites/internal/client"
)

type page struct {
	name  string
	icon  fyne.Resource
	build func() fyne.CanvasObject
}

type ui struct {
	update        *release // a newer ForgeSites, when there is one
	uninstallMode bool     // started by the uninstaller with --uninstall
	app           fyne.App
	win           fyne.Window

	jobStates map[string]string // job id -> state last seen (watchJobs)

	mu      sync.Mutex
	client  *client.Client
	connErr string

	sites []api.SiteView
	st    api.Status
	last  string // JSON of the last data, to redraw only on change

	pages   []page
	current int
	content *fyne.Container
	rail    *fyne.Container // the icon rail (shell.go)

	paletteOpen bool   // the Ctrl+K search box is showing
	paletteEsc  func() // closes it

	webProblem      string // another program holds the .test port on Windows
	stopped         bool   // ForgeSites' service is switched off (Stop ForgeSites)
	selectedSite    string
	siteFilter      string
	siteTab         string // the tab open on a site's page
	siteFilterEntry *widget.Entry
	pan             pantheonState
	node            nodeState
	video           videoState
	snaps           snapState
	ai              aiState
	mail            *mailSummary // newest Mailpit messages, for Home
	selectedService string
	offeredSetup    bool
	setupView       fyne.CanvasObject
}

func main() {
	moveFromSiteMan()
	watchSlowStart()
	if f := slowStartFile(); f != "" {
		_ = os.Remove(f + ".old")
		_ = os.Rename(f, f+".old") // keep only this start's report
	}
	crashed := keepCrashes()
	startTimes.mark("crash log")
	a := app.NewWithID(appID)
	startTimes.mark("app")
	a.Settings().SetTheme(siteTheme{})
	a.SetIcon(appIcon)
	startTimes.mark("theme")
	w := a.NewWindow("ForgeSites")
	startTimes.mark("new window")
	w.SetIcon(appIcon)
	u := &ui{app: a, win: w, content: container.NewStack()}
	// --uninstall: the installer's uninstaller asks the app to remove ForgeSites
	// from WSL and Windows, then the app quits.
	u.uninstallMode = slices.Contains(os.Args[1:], "--uninstall")
	u.initPages()
	w.SetContent(u.shell())
	ctrlK := &desktop.CustomShortcut{KeyName: fyne.KeyK, Modifier: fyne.KeyModifierShortcutDefault}
	w.Canvas().AddShortcut(ctrlK, func(fyne.Shortcut) { u.palette() })
	w.Canvas().SetOnTypedKey(func(e *fyne.KeyEvent) {
		if e.Name == fyne.KeyEscape && u.paletteOpen && u.paletteEsc != nil {
			u.paletteEsc()
		}
	})
	w.Resize(fyne.NewSize(1100, 720))
	u.show(0)
	startTimes.mark("home")

	// Show the last known state at once; WSL can take a while to wake up.
	if l, ok := loadLast(); ok {
		u.st, u.sites, u.last = l.Status, l.Sites, "cached"
		w.SetTitle("ForgeSites (updating…)")
		u.redraw()
		startTimes.mark("cached state")
	}
	if crashed != "" {
		u.showCrash(crashed)
	}
	a.Lifecycle().SetOnStarted(func() { startTimes.mark("window") })
	go refreshStartup()
	go func() {
		s, err := probe() // one WSL call for everything startup needs
		startTimes.mark("WSL")
		if err == nil {
			// A new build installs itself and starts the agent; otherwise
			// the agent starts here (it holds no ports, so it's always safe).
			if !u.uninstallMode && u.keepWSLCurrent(s) {
				startTimes.mark("update")
				s.Active = true
			} else if u.startAgent(s) {
				startTimes.mark("agent start")
				s.Active = true
			}
			if s.Active && s.Token != "" {
				u.useAgent(s) // talk to it straight away, without asking WSL again
			}
		}
		u.refresh()
		startTimes.mark("sites")
		fyne.Do(func() { w.SetTitle("ForgeSites") })
		if u.uninstallMode {
			fyne.Do(u.uninstall)
			return
		}
		go u.ensureMailpit(s)
		if !u.uninstallMode {
			go u.watchUpdates()
		}
		for range time.Tick(10 * time.Second) {
			u.refresh()
		}
	}()
	w.ShowAndRun()
	// Closing the app stops nothing: ForgeSites keeps serving until you stop it.
}

// initPages lists the pages; the rail groups them into places (shell.go).
func (u *ui) initPages() {
	u.pages = []page{
		{"Home", theme.HomeIcon(), u.homePage},
		{"Sites", theme.GridIcon(), u.sitesPage},
		{"General", slidersIcon, u.generalPage},
		{"PHP", phpIcon, u.phpPage},
		{"Services", theme.StorageIcon(), u.servicesPage},
		{"Node", theme.ListIcon(), u.nodePage},
		{"Video", theme.MediaVideoIcon(), u.videoPage},
		{"Mail", theme.MailComposeIcon(), u.mailPage},
		{"Pantheon", theme.UploadIcon(), u.pantheonPage},
		{"WP Engine", theme.DownloadIcon(), u.wpenginePage},
		{"AI", theme.ComputerIcon(), u.aiPage},
		{"Setup", theme.SettingsIcon(), u.setupPage},
		{"About", theme.InfoIcon(), u.aboutPage},
	}
}

// show switches to page i.
func (u *ui) show(i int) {
	u.current = i
	u.redraw()
}

// redraw rebuilds the current page from the data in u.
func (u *ui) redraw() {
	var o fyne.CanvasObject
	switch name := u.pages[u.current].name; placeOf(name).name {
	case "Settings":
		o = u.settingsPlace(name)
	case "Hosting":
		o = u.hostingPlace(name)
	case "Tools":
		o = u.toolsPlace(name)
	default:
		o = u.pages[u.current].build()
	}
	u.content.Objects = []fyne.CanvasObject{o}
	u.content.Refresh()
	u.drawRail()
}

func (u *ui) pageIndex(name string) int {
	for i, p := range u.pages {
		if p.name == name {
			return i
		}
	}
	return 0
}

// refresh reloads status and sites from the daemon and redraws when
// something changed. Safe from any goroutine.
func (u *ui) refresh() {
	u.mu.Lock()
	c := u.client
	u.mu.Unlock()
	if c == nil {
		s, err := probe()
		if err == nil && s.Token == "" {
			err = errNotSetUp
		}
		if err == nil && !s.Active {
			err = errStopped
		}
		base, token := s.base(), s.Token
		if err != nil {
			stopped := err == errStopped
			fyne.Do(func() { u.stopped = stopped })
			fyne.Do(func() {
				changed := u.connErr != err.Error()
				u.connErr = err.Error()
				if !u.offeredSetup && !stopped {
					u.offeredSetup = true
					u.goTo("Setup")
					return
				}
				if changed {
					u.redraw()
				}
			})
			return
		}
		c = client.New(base, token)
		u.mu.Lock()
		u.client = c
		u.mu.Unlock()
	}
	var st api.Status
	var sites []api.SiteView
	err := c.Do("GET", "/v1/status", nil, &st)
	if err == nil {
		err = c.Do("GET", "/v1/sites", nil, &sites)
	}
	if err != nil {
		u.mu.Lock()
		u.client = nil // the token may have changed; reconnect next time
		u.mu.Unlock()
		fyne.Do(func() {
			if u.connErr != err.Error() {
				u.connErr = "ForgeSites isn't answering in WSL: " + err.Error()
				u.redraw()
			}
		})
		return
	}
	var names []string
	for _, s := range sites {
		names = append(names, s.Domains...)
	}
	writeSitesFile(names)
	st.LastSync = time.Time{} // changes every sync; not worth a redraw
	web := ""
	if st.Parts.Web {
		web = checkWeb(st.Settings.HTTPPort, st.Settings.TLD)
	}
	var mail *mailSummary
	if st.Parts.Mail {
		mail = fetchMail(st.Mail)
	}
	data, _ := json.Marshal([]any{st, sites, web, mail})
	saveLast(st, sites)
	fyne.Do(func() {
		wasErr := u.connErr != ""
		u.connErr, u.stopped = "", false
		u.st, u.sites, u.webProblem, u.mail = st, sites, web, mail
		u.watchJobs()
		if string(data) != u.last || wasErr {
			u.last = string(data)
			u.redraw()
		}
	})
}

var errNotSetUp = fmt.Errorf("ForgeSites isn't set up in WSL yet: open Setup and press Start")

var errStopped = fmt.Errorf("ForgeSites isn't running in WSL. Press Start ForgeSites to see your sites again.")

// connected reports whether the daemon answered the last refresh.
func (u *ui) connected() bool { return u.connErr == "" && u.last != "" }

// call sends a change to the daemon, then refreshes; errors go to a dialog.
func (u *ui) call(method, path string, body any) {
	go func() {
		u.mu.Lock()
		c := u.client
		u.mu.Unlock()
		if c == nil {
			fyne.Do(func() { dialog.ShowError(fmt.Errorf("ForgeSites isn't running in WSL"), u.win) })
			return
		}
		if err := c.Do(method, path, body, nil); err != nil {
			fyne.Do(func() { dialog.ShowError(err, u.win) })
		}
		u.refresh()
	}()
}

func (u *ui) getRaw(path string) ([]byte, error) {
	u.mu.Lock()
	c := u.client
	u.mu.Unlock()
	if c == nil {
		return nil, fmt.Errorf("ForgeSites isn't running in WSL")
	}
	req, err := http.NewRequest("GET", c.Base+path, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+c.Token)
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("%s: %s", resp.Status, strings.TrimSpace(string(data)))
	}
	return data, err
}

// runLong runs fn (a WSL command) with a progress dialog and shows its output.
func (u *ui) runLong(title string, fn func() (string, error), then ...func()) {
	bar := widget.NewProgressBarInfinite()
	prog := dialog.NewCustomWithoutButtons(title, container.NewVBox(widget.NewLabel("This can take a few minutes."), bar), u.win)
	prog.Show()
	go func() {
		out, err := fn()
		fyne.Do(func() {
			prog.Hide()
			text := tail(strings.TrimSpace(out), 20)
			if err != nil {
				text = strings.TrimSpace(text + "\n\n" + err.Error())
			}
			if text == "" {
				text = "Done."
			}
			box := widget.NewMultiLineEntry()
			box.SetText(text)
			box.TextStyle = fyne.TextStyle{Monospace: true}
			box.SetMinRowsVisible(10)
			res := dialog.NewCustom(title, "Close", box, u.win)
			res.Resize(fyne.NewSize(700, 360))
			res.SetOnClosed(func() {
				for _, f := range then {
					f()
				}
			})
			res.Show()
		})
		u.refresh()
	}()
}

// runLive runs a WSL script in a window that shows its output as it comes,
// for long installs (apt, downloads).
func (u *ui) runLive(title string, asRoot bool, script string, then ...func()) {
	out := widget.NewMultiLineEntry()
	out.TextStyle = fyne.TextStyle{Monospace: true}
	out.Wrapping = fyne.TextWrapBreak
	out.SetMinRowsVisible(14)
	status := widget.NewLabel("Running... this can take a few minutes.")
	bar := widget.NewProgressBarInfinite()
	d := dialog.NewCustom(title, "Close", container.NewBorder(container.NewVBox(status, bar), nil, nil, nil, out), u.win)
	d.Resize(fyne.NewSize(820, 480))
	d.Show()
	var lines []string
	go func() {
		err := wslStream(asRoot, script, func(l string, replace bool) {
			fyne.Do(func() {
				if replace && len(lines) > 0 {
					lines[len(lines)-1] = l
				} else {
					lines = append(lines, l)
				}
				if len(lines) > 400 {
					lines = lines[len(lines)-400:]
				}
				if step, ok := strings.CutPrefix(strings.TrimSpace(l), "== "); ok {
					status.SetText(step + "...")
				}
				out.SetText(strings.Join(lines, "\n"))
				out.CursorRow = len(lines)
				out.Refresh()
			})
		})
		fyne.Do(func() {
			bar.Stop()
			bar.Hide()
			if err != nil {
				status.SetText("✗ Failed: " + err.Error())
				status.TextStyle = fyne.TextStyle{Bold: true}
				status.Importance = widget.DangerImportance
				status.Refresh()
			} else {
				status.SetText("✓ Finished. You can close this window.")
				status.Importance = widget.SuccessImportance
				status.TextStyle = fyne.TextStyle{Bold: true}
				status.Refresh()
				u.app.SendNotification(fyne.NewNotification("ForgeSites", title+": finished"))
			}
			for _, f := range then {
				f()
			}
		})
		u.refresh()
	}()
}

// wslUser is the WSL user ForgeSites runs as.
func wslUser() (string, error) {
	out, err := wsl("id -un")
	return strings.TrimSpace(out), err
}

// installed reports whether this ForgeSites.exe came from the installer (it puts
// uninstall.exe next to it), not from the zip.
func installed() bool {
	exe, err := os.Executable()
	if err != nil {
		return false
	}
	_, err = os.Stat(filepath.Join(filepath.Dir(exe), "uninstall.exe"))
	return err == nil
}
