package main

import (
	"encoding/json"
	"errors"
	"net/url"
	"slices"
	"strings"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	"siteman/internal/api"
)

// panStatus is `siteman pantheon status --json`.
type panStatus struct {
	Installed bool     `json:"installed"`
	Path      string   `json:"path"`
	Own       bool     `json:"own"`
	Saved     []string `json:"saved"`
	Version   string   `json:"version"`
	PHP       string   `json:"php"`
	LoggedIn  bool     `json:"logged_in"`
	Email     string   `json:"email"`
	SSHKey    string   `json:"ssh_key"`
	KeyAdded  bool     `json:"key_added"`
	Missing   []string `json:"missing"`
	Error     string   `json:"error"`
}

type panSite struct {
	Name      string `json:"name"`
	Framework string `json:"framework"`
}

// pantheonState is what the app knows about Terminus, loaded lazily since
// each Terminus call takes a second or two.
type pantheonState struct {
	status   *panStatus
	loading  bool
	err      string
	sites    []panSite
	sitesErr string
	loadingS bool
	envs     map[string][]string
	envSel   map[string]string // local site -> chosen environment
}

const machineTokenURL = "https://dashboard.pantheon.io/personal-settings/machine-tokens"

// loadPantheon refreshes Terminus's status in the background, then redraws.
func (u *ui) loadPantheon() {
	if u.pan.loading {
		return
	}
	u.pan.loading = true
	go func() {
		out, err := wsl("siteman pantheon status --json")
		var st panStatus
		if err == nil {
			err = json.Unmarshal([]byte(out), &st)
		}
		fyne.Do(func() {
			u.pan.loading = false
			if err != nil {
				u.pan.err = err.Error()
			} else {
				u.pan.err = ""
				u.pan.status = &st
			}
			u.redraw()
		})
	}()
}

func (u *ui) loadPantheonSites() {
	if u.pan.loadingS {
		return
	}
	u.pan.loadingS = true
	go func() {
		out, err := wslRun(false, "siteman pantheon sites --json")
		var sites []panSite
		if err == nil {
			err = json.Unmarshal([]byte(out), &sites)
		} else {
			err = errors.New(strings.TrimSpace(out))
		}
		fyne.Do(func() {
			u.pan.loadingS = false
			if err != nil {
				u.pan.sitesErr = err.Error()
			} else {
				u.pan.sitesErr = ""
				u.pan.sites = sites
			}
			u.redraw()
		})
	}()
}

func (u *ui) loadEnvs(site string) {
	if u.pan.envs == nil {
		u.pan.envs = map[string][]string{}
	}
	if _, ok := u.pan.envs[site]; ok {
		return
	}
	u.pan.envs[site] = nil // loading
	go func() {
		out, err := wsl("siteman pantheon envs " + shq(site) + " --json")
		var envs []string
		if err != nil || json.Unmarshal([]byte(out), &envs) != nil || len(envs) == 0 {
			envs = []string{"dev", "test", "live"}
		}
		fyne.Do(func() {
			u.pan.envs[site] = envs
			u.redraw()
		})
	}()
}

// afterPantheon reloads Terminus's state once a live window's command ends.
func (u *ui) afterPantheon() {
	u.pan.status = nil
	u.loadPantheon()
}

// pantheonPage is Terminus: install, log in, the SSH key, and commands.
func (u *ui) pantheonPage() fyne.CanvasObject {
	intro := "Terminus is Pantheon's command line. SiteMan installs it, keeps your login, and uses it to pull and push each site's database and files (see the Pantheon part of a site on the Sites page)."
	st := u.pan.status
	if st == nil {
		if u.pan.err != "" {
			retry := widget.NewButton("Try Again", u.loadPantheon)
			return pageLayout("Pantheon", intro, nil, group(row("Couldn't check Terminus", "", retry), muted(u.pan.err)))
		}
		u.loadPantheon()
		return pageLayout("Pantheon", intro, nil, group(widget.NewLabel("Checking Terminus..."), widget.NewProgressBarInfinite()))
	}

	install := widget.NewButtonWithIcon("Install Terminus", theme.DownloadIcon(), u.installTerminus)
	if !st.Installed {
		install.Importance = widget.HighImportance
		rows := []fyne.CanvasObject{row("Terminus isn't installed", "", install),
			muted("SiteMan downloads Terminus and wp-cli (a few MB each) and installs rsync and the PHP extensions they need. A Terminus you installed yourself is used instead when it's on PATH or in ~/.composer, ~/vendor/bin, ~/terminus, ~/.local/bin or /usr/local/bin.")}
		if st.Error != "" {
			rows = append(rows, danger(st.Error))
		}
		return pageLayout("Pantheon", intro, nil, group(rows...))
	}
	install.SetText("Update")
	install.Importance = widget.LowImportance
	ver := "Terminus " + st.Version
	detail := ""
	if st.Own {
		if st.PHP != "" {
			ver += ", run with PHP " + st.PHP
		}
	} else {
		detail = "Yours, already installed: " + shorten(st.Path, 60)
		install.SetText("Install Missing")
		if len(st.Missing) == 0 {
			install.Hide()
		}
	}
	head := container.NewVBox(widget.NewLabelWithStyle(ver, fyne.TextAlignLeading, fyne.TextStyle{Bold: true}))
	if detail != "" {
		head.Add(note(detail))
	}
	termRows := []fyne.CanvasObject{
		container.NewBorder(nil, nil, container.NewHBox(dot(st.Error == ""), head), install),
	}
	if len(st.Missing) > 0 {
		termRows = append(termRows, muted("Missing: "+strings.Join(st.Missing, ", ")+". Press Update to install them."))
	}
	if st.Error != "" {
		termRows = append(termRows, danger(st.Error))
	}

	// Login.
	var loginRows []fyne.CanvasObject
	if st.LoggedIn {
		logout := widget.NewButton("Log Out", func() {
			dialog.ShowConfirm("Log out of Pantheon?", "Terminus forgets your machine token. Pull and push stop working until you log in again.", func(ok bool) {
				if ok {
					u.runLong("Logging out", func() (string, error) {
						out, err := wslRun(false, "siteman pantheon logout")
						fyne.Do(u.afterPantheon)
						return out, err
					})
				}
			}, u.win)
		})
		logout.Importance = widget.LowImportance
		loginRows = append(loginRows, container.NewBorder(nil, nil,
			container.NewHBox(dot(true), widget.NewLabelWithStyle("Logged in as "+st.Email, fyne.TextAlignLeading, fyne.TextStyle{Bold: true})), logout))
	} else {
		token := widget.NewPasswordEntry()
		token.SetPlaceHolder("Paste your machine token")
		login := widget.NewButton("Log In", nil)
		login.Importance = widget.HighImportance
		login.OnTapped = func() {
			t := strings.TrimSpace(token.Text)
			if t == "" {
				return
			}
			u.runLong("Logging in to Pantheon", func() (string, error) {
				out, err := wslInput("siteman pantheon login", t+"\n")
				fyne.Do(u.afterPantheon)
				return out, err
			})
		}
		token.OnSubmitted = func(string) { login.OnTapped() }
		link, _ := url.Parse(machineTokenURL)
		loginRows = append(loginRows,
			container.NewBorder(nil, nil, container.NewHBox(dot(false), widget.NewLabel("Not logged in")), nil))
		for _, e := range st.Saved {
			e := e
			again := widget.NewButton("Log In", func() {
				u.runLong("Logging in to Pantheon", func() (string, error) {
					out, err := wslRun(false, "siteman pantheon login "+shq("--email="+e))
					fyne.Do(u.afterPantheon)
					return out, err
				})
			})
			loginRows = append(loginRows, row(e, "Machine token saved by Terminus", again))
		}
		email := widget.NewEntry()
		email.SetPlaceHolder("you@blacksmith.agency")
		emailLogin := widget.NewButton("Log In", func() {
			e := strings.TrimSpace(email.Text)
			if e == "" {
				return
			}
			go func() {
				out, err := wslRun(false, "siteman pantheon login "+shq("--email="+e))
				fyne.Do(func() {
					switch {
					case err == nil:
						u.afterPantheon()
					case strings.Contains(out, "no machine token saved"):
						u.askToken(e)
					default:
						dialog.ShowError(errors.New(strings.TrimSpace(out)), u.win)
					}
				})
			}()
		})
		if len(st.Saved) == 0 {
			loginRows = append(loginRows,
				container.NewBorder(nil, nil, widget.NewLabel("Email"), emailLogin, email),
				muted("If you added a machine token in Terminus before, your email is enough. Otherwise paste the token below."))
		}
		loginRows = append(loginRows,
			container.NewBorder(nil, nil, widget.NewLabel("Token"), login, token),
			container.NewHBox(muted("Create one in Pantheon under Personal Settings, Machine Tokens:"), widget.NewHyperlink("open", link)),
		)
	}

	// SSH key, for files over SFTP.
	keyText, keyDetail := "No SSH key yet", "SiteMan creates one and adds it to your Pantheon account"
	if st.SSHKey != "" {
		keyText = shorten(st.SSHKey, 48)
		keyDetail = "Not added to Pantheon by SiteMan yet"
		if st.KeyAdded {
			keyDetail = "Added to your Pantheon account"
		}
	}
	addKey := widget.NewButton("Add to Pantheon", func() {
		u.runLive("Adding your SSH key to Pantheon", false, "siteman pantheon key", u.afterPantheon)
	})
	if st.KeyAdded {
		addKey.SetText("Add Again")
		addKey.Importance = widget.LowImportance
	}
	if !st.LoggedIn {
		addKey.Disable()
	}
	keyRows := []fyne.CanvasObject{row(keyText, keyDetail, addKey),
		muted("Files go over Pantheon's SFTP, which needs the key. SiteMan also adds it by itself before the first file pull or push.")}

	// Commands.
	cmd := widget.NewSelectEntry([]string{"site:list", "org:list", "auth:whoami", "env:list SITE", "env:info SITE.ENV",
		"backup:list SITE.ENV", "env:clear-cache SITE.ENV", "remote:wp SITE.ENV -- plugin list", "upstream:updates:list SITE", "workflow:list SITE"})
	cmd.SetPlaceHolder("site:list")
	run := widget.NewButtonWithIcon("Run", theme.MediaPlayIcon(), nil)
	run.OnTapped = func() {
		text := strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(cmd.Text), "terminus "))
		if text == "" {
			text = "site:list"
		}
		u.runLive("terminus "+shorten(text, 50), false, "siteman terminus "+text+" --no-interaction </dev/null")
	}
	cmd.OnSubmitted = func(string) { run.OnTapped() }
	if !st.LoggedIn {
		run.Disable()
	}
	cmdRows := []fyne.CanvasObject{
		container.NewBorder(nil, nil, widget.NewLabel("terminus"), run, cmd),
		muted("Replace SITE and ENV with a site name and dev, test, live or a multidev. Commands that ask for confirmation need --yes. In a WSL terminal, terminus works too."),
	}

	refresh := widget.NewButtonWithIcon("", theme.ViewRefreshIcon(), func() { u.pan.status = nil; u.pan.sites = nil; u.loadPantheon() })
	refresh.Importance = widget.LowImportance
	return pageLayout("Pantheon", intro, refresh,
		section("Terminus", termRows...),
		section("Login", loginRows...),
		section("SSH key", keyRows...),
		section("Run a command", cmdRows...),
	)
}

func danger(text string) *widget.Label {
	l := widget.NewLabel(text)
	l.Wrapping = fyne.TextWrapWord
	l.Importance = widget.DangerImportance
	return l
}

// installTerminus installs what it needs as root, then Terminus as the user.
func (u *ui) installTerminus() {
	go func() {
		user, err := wslUser()
		fyne.Do(func() {
			if err != nil {
				dialog.ShowError(err, u.win)
				return
			}
			u.runLive("Installing Terminus", true,
				"siteman pantheon prepare && runuser -l "+shq(user)+" -c "+shq("siteman pantheon install"), u.afterPantheon)
		})
	}()
}

// pantheonSection is the Pantheon part of a site's details.
func (u *ui) pantheonSection(s api.SiteView) fyne.CanvasObject {
	st := u.pan.status
	goPage := widget.NewButton("Open Pantheon Page", func() { u.nav.Select(u.pageIndex("Pantheon")) })
	switch {
	case st == nil:
		u.loadPantheon()
		return section("Pantheon", widget.NewLabel("Checking Terminus..."))
	case !st.Installed:
		return section("Pantheon", row("Terminus isn't installed", "Needed to pull and push", goPage))
	case !st.LoggedIn:
		return section("Pantheon", row("Not logged in to Pantheon", "Add your machine token first", goPage))
	}

	if s.Pantheon == "" {
		if u.pan.sites == nil {
			if u.pan.sitesErr != "" {
				retry := widget.NewButton("Try Again", func() { u.pan.sitesErr = ""; u.loadPantheonSites() })
				return section("Pantheon", row("Couldn't list your Pantheon sites", "", retry), muted(u.pan.sitesErr))
			}
			u.loadPantheonSites()
			return section("Pantheon", widget.NewLabel("Loading your Pantheon sites..."))
		}
		var names []string
		for _, p := range u.pan.sites {
			names = append(names, p.Name)
		}
		sel := widget.NewSelect(names, nil)
		sel.PlaceHolder = "Choose its Pantheon site"
		if slices.Contains(names, s.Name) {
			sel.SetSelected(s.Name)
		}
		link := widget.NewButton("Link", func() {
			if sel.Selected != "" {
				u.call("POST", "/v1/sites/"+s.Name+"/pantheon", map[string]string{"site": sel.Selected})
			}
		})
		link.Importance = widget.HighImportance
		return section("Pantheon",
			container.NewBorder(nil, nil, widget.NewLabel("Site"), link, sel),
			muted("Link this site to its Pantheon site to pull and push its database and files."))
	}

	u.loadEnvs(s.Pantheon)
	envs := u.pan.envs[s.Pantheon]
	if envs == nil {
		return section("Pantheon", kv("Site", widget.NewLabel(s.Pantheon)), widget.NewLabel("Loading environments..."))
	}
	if u.pan.envSel == nil {
		u.pan.envSel = map[string]string{}
	}
	env := u.pan.envSel[s.Name]
	if !slices.Contains(envs, env) {
		env = envs[0]
		if slices.Contains(envs, "live") {
			env = "live" // pulls usually want the real content
		}
	}
	envPick := widget.NewSelect(envs, func(v string) { u.pan.envSel[s.Name] = v })
	envPick.SetSelected(env)
	unlink := widget.NewButton("Change", func() {
		u.call("POST", "/v1/sites/"+s.Name+"/pantheon", map[string]string{"site": ""})
	})
	unlink.Importance = widget.LowImportance
	pull := widget.NewButtonWithIcon("Pull...", theme.DownloadIcon(), func() { u.syncDialog(s, "pull", envPick.Selected) })
	pull.Importance = widget.HighImportance
	push := widget.NewButtonWithIcon("Push...", theme.UploadIcon(), func() { u.syncDialog(s, "push", envPick.Selected) })
	dash, _ := url.Parse("https://dashboard.pantheon.io/sites")
	return section("Pantheon",
		kv("Site", container.NewHBox(widget.NewLabel(s.Pantheon), unlink)),
		kv("Environment", container.NewGridWrap(fyne.NewSize(200, 38), envPick)),
		container.NewHBox(pull, push, widget.NewHyperlink("Pantheon dashboard", dash)),
	)
}

// syncDialog asks what to pull or push, then runs it in a live window.
func (u *ui) syncDialog(s api.SiteView, verb, env string) {
	if env == "" {
		return
	}
	target := s.Pantheon + "." + env
	if verb == "push" && env == "live" {
		dialog.ShowInformation("Not to live", "SiteMan never pushes to live. Push to dev, test or a multidev, then deploy from Pantheon.", u.win)
		return
	}
	db := widget.NewCheck("Database", nil)
	files := widget.NewCheck("Files ("+map[bool]string{true: "wp-content/uploads", false: "sites/default/files"}[s.Kind == "wordpress"]+")", nil)
	backup := widget.NewCheck("", nil)
	db.SetChecked(true)
	backup.SetChecked(true)
	var title, intro, button string
	if verb == "pull" {
		files.SetChecked(true)
		title = "Pull from " + target
		intro = "Replaces " + s.Name + "'s local database with " + target + "'s and copies its files here. Local files that aren't on Pantheon stay."
		backup.SetText("Make a fresh backup on Pantheon first (otherwise the latest one is used)")
		button = "Pull"
	} else {
		title = "Push to " + target
		intro = "Replaces " + target + "'s database with " + s.Name + "'s local one and copies the local files up. Other people working on " + env + " lose their changes."
		backup.SetText("Back up " + target + "'s database first")
		button = "Push"
	}
	body := container.NewVBox(muted(intro), db, files, backup)
	d := dialog.NewCustomConfirm(title, button, "Cancel", body, func(ok bool) {
		if !ok || (!db.Checked && !files.Checked) {
			return
		}
		args := []string{"siteman", "pantheon", verb, s.Name, map[string]string{"pull": "--from", "push": "--to"}[verb], env}
		if db.Checked {
			args = append(args, "--db")
		}
		if files.Checked {
			args = append(args, "--files")
		}
		if !backup.Checked {
			args = append(args, "--no-backup")
		}
		for i := range args {
			args[i] = shq(args[i])
		}
		go func() {
			user, err := wslUser()
			fyne.Do(func() {
				if err != nil {
					dialog.ShowError(err, u.win)
					return
				}
				// rsync and ssh are installed as root first when missing.
				u.runLive(title, true, "siteman pantheon prepare >/dev/null && runuser -l "+shq(user)+" -c "+shq(strings.Join(args, " ")))
			})
		}()
	}, u.win)
	d.Resize(fyne.NewSize(560, 300))
	d.Show()
}

// askToken asks for a machine token when Terminus has none for the email.
func (u *ui) askToken(email string) {
	token := widget.NewPasswordEntry()
	token.SetPlaceHolder("Paste your machine token")
	link, _ := url.Parse(machineTokenURL)
	body := container.NewVBox(
		muted("Terminus has no machine token for "+email+" yet. Paste one; Terminus keeps it, so this is the only time."),
		token,
		container.NewHBox(muted("Create one in Pantheon (Personal Settings, Machine Tokens):"), widget.NewHyperlink("open", link)),
	)
	d := dialog.NewCustomConfirm("Machine token needed", "Log In", "Cancel", body, func(ok bool) {
		t := strings.TrimSpace(token.Text)
		if !ok || t == "" {
			return
		}
		u.runLong("Logging in to Pantheon", func() (string, error) {
			out, err := wslInput("siteman pantheon login", t+"\n")
			fyne.Do(u.afterPantheon)
			return out, err
		})
	}, u.win)
	d.Resize(fyne.NewSize(560, 220))
	d.Show()
}
