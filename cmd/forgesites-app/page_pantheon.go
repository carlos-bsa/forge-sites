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

	"forgesites/internal/api"
)

// panStatus is `forgesites pantheon status --json`.
type panStatus struct {
	Installed bool         `json:"installed"`
	Path      string       `json:"path"`
	Own       bool         `json:"own"`
	Saved     []string     `json:"saved"`
	Accounts  []panAccount `json:"accounts"`
	Version   string       `json:"version"`
	PHP       string       `json:"php"`
	LoggedIn  bool         `json:"logged_in"`
	Email     string       `json:"email"`
	SSHKey    string       `json:"ssh_key"`
	KeyAdded  bool         `json:"key_added"`
	Missing   []string     `json:"missing"`
	Error     string       `json:"error"`
}

// panAccount is one Pantheon login (Terminus's saved machine token) and its
// SSH key.
type panAccount struct {
	Email    string `json:"email"`
	Active   bool   `json:"active"`
	SSHKey   string `json:"ssh_key"`
	KeyAdded bool   `json:"key_added"`
	OwnKey   bool   `json:"own_key"`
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
	cmd      string            // the command box's text (kept across redraws)
}

const machineTokenURL = "https://dashboard.pantheon.io/personal-settings/machine-tokens"

// loadPantheon refreshes Terminus's status in the background, then redraws.
func (u *ui) loadPantheon() {
	if u.pan.loading {
		return
	}
	u.pan.loading = true
	go func() {
		out, err := wsl("forgesites pantheon status --json")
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
		out, err := wslRun(false, "forgesites pantheon sites --json")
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

// envsKey is where a Pantheon site's environments are kept between starts.
func envsKey(site string) string { return "pantheon.envs." + site }

// envsFor is the Pantheon site's environments as last fetched (kept in the
// app's preferences), or nil if they never were.
func (u *ui) envsFor(site string) []string {
	if envs := u.pan.envs[site]; len(envs) > 0 {
		return envs
	}
	return u.app.Preferences().StringList(envsKey(site))
}

// loadEnvs asks Pantheon for site's environments (multidevs included) in the
// background, keeps them (Pull and Push offer them from then on, also after
// a restart) and hands them to then on the UI thread. It runs the first time
// a site's environments are needed and when Refresh Environments is pressed
// on the Hosting tab. then gets nil if Pantheon couldn't be asked; the kept
// list stays.
func (u *ui) loadEnvs(site string, then func([]string)) {
	if u.pan.envs == nil {
		u.pan.envs = map[string][]string{}
	}
	go func() {
		out, err := wsl("forgesites pantheon envs " + shq(site) + " --json")
		var envs []string
		if err != nil || json.Unmarshal([]byte(out), &envs) != nil {
			envs = nil
		}
		fyne.Do(func() {
			if len(envs) > 0 {
				u.pan.envs[site] = envs
				u.app.Preferences().SetStringList(envsKey(site), envs)
			}
			if then != nil {
				then(envs)
			}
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
	intro := "Terminus is Pantheon's command line. ForgeSites installs it, keeps your login, and uses it to pull and push each site's database and files (see the Pantheon part of a site on the Sites page)."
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
			muted("ForgeSites downloads Terminus and wp-cli (a few MB each) and installs rsync and the PHP extensions they need. A Terminus you installed yourself is used instead when it's on PATH or in ~/.composer, ~/vendor/bin, ~/terminus, ~/.local/bin or /usr/local/bin.")}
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

	// Accounts: every login Terminus keeps a token for, one in use.
	var loginRows []fyne.CanvasObject
	if !st.LoggedIn {
		loginRows = append(loginRows, container.NewBorder(nil, nil, container.NewHBox(dot(false), widget.NewLabel("Not logged in")), nil))
	}
	for _, a := range st.Accounts {
		a := a
		detail := "No SSH key yet"
		if a.SSHKey != "" {
			detail = "Key " + a.SSHKey[strings.LastIndex(a.SSHKey, "/")+1:]
			if a.KeyAdded {
				detail += ", added to this account"
			} else {
				detail += ", not added by ForgeSites yet"
			}
		}
		if a.Active {
			detail = "In use · " + detail
		}
		var btns []fyne.CanvasObject
		if !a.Active {
			use := widget.NewButton("Use", func() {
				u.runLong("Switching to "+a.Email, func() (string, error) {
					out, err := wslRun(false, "forgesites pantheon login "+shq("--email="+a.Email))
					fyne.Do(u.afterPantheon)
					return out, err
				})
			})
			use.Importance = widget.HighImportance
			btns = append(btns, use)
		}
		key := widget.NewButton("SSH Key...", func() { u.keyDialog(a) })
		key.Importance = widget.LowImportance
		out := widget.NewButton("Log Out", func() {
			dialog.ShowConfirm("Log out "+a.Email+"?", "Terminus forgets this account's machine token; your other accounts stay. To use it again, paste a machine token.", func(ok bool) {
				if ok {
					u.runLong("Logging out", func() (string, error) {
						out, err := wslRun(false, "forgesites pantheon forget "+shq(a.Email))
						fyne.Do(u.afterPantheon)
						return out, err
					})
				}
			}, u.win)
		})
		out.Importance = widget.LowImportance
		btns = append(btns, key, out)
		title := widget.NewLabelWithStyle(a.Email, fyne.TextAlignLeading, fyne.TextStyle{Bold: a.Active})
		loginRows = append(loginRows, container.NewBorder(nil, nil,
			container.NewHBox(dot(a.Active), container.NewVBox(title, note(detail))), container.NewCenter(container.NewHBox(btns...))))
	}

	token := widget.NewPasswordEntry()
	token.SetPlaceHolder("Paste a machine token")
	login := widget.NewButton("Log In", nil)
	login.Importance = widget.HighImportance
	if len(st.Accounts) > 0 {
		login.SetText("Add Account")
		login.Importance = widget.MediumImportance
	}
	login.OnTapped = func() {
		t := strings.TrimSpace(token.Text)
		if t == "" {
			return
		}
		u.runLong("Logging in to Pantheon", func() (string, error) {
			out, err := wslInput("forgesites pantheon login", t+"\n")
			fyne.Do(u.afterPantheon)
			return out, err
		})
	}
	token.OnSubmitted = func(string) { login.OnTapped() }
	link, _ := url.Parse(machineTokenURL)
	if len(st.Accounts) == 0 {
		email := widget.NewEntry()
		email.SetPlaceHolder("you@blacksmith.agency")
		emailLogin := widget.NewButton("Log In", func() {
			e := strings.TrimSpace(email.Text)
			if e == "" {
				return
			}
			go func() {
				out, err := wslRun(false, "forgesites pantheon login "+shq("--email="+e))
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
		loginRows = append(loginRows,
			container.NewBorder(nil, nil, widget.NewLabel("Email"), emailLogin, email),
			muted("If you added a machine token in Terminus before, your email is enough. Otherwise paste the token below."))
	}
	tokenLabel := "Token"
	if len(st.Accounts) > 0 {
		tokenLabel = "Another account"
	}
	loginRows = append(loginRows,
		container.NewBorder(nil, nil, widget.NewLabel(tokenLabel), login, token),
		container.NewBorder(nil, nil, nil, widget.NewHyperlink("Open Machine Tokens", link),
			muted("Create a token in Pantheon's dashboard, Personal Settings, Machine Tokens (logged in to that account).")),
	)
	if len(st.Accounts) > 1 {
		all := widget.NewButton("Log Out of All", func() {
			dialog.ShowConfirm("Log out of every Pantheon account?", "Terminus forgets all the machine tokens. Pull and push stop working until you log in again.", func(ok bool) {
				if ok {
					u.runLong("Logging out", func() (string, error) {
						out, err := wslRun(false, "forgesites pantheon logout")
						fyne.Do(u.afterPantheon)
						return out, err
					})
				}
			}, u.win)
		})
		all.Importance = widget.LowImportance
		loginRows = append(loginRows, container.NewBorder(nil, nil, nil, all,
			muted("Pulls and pushes switch by themselves to the account a site was linked with.")))
	}

	loginRows = append(loginRows, muted("Each account's SSH key is what file pulls and pushes (Pantheon's SFTP) and remote commands use. SSH Key... picks or creates it and adds it to that account; ForgeSites also adds it by itself before the first file pull or push."))

	// Commands.
	if st.LoggedIn && u.pan.sites == nil && u.pan.sitesErr == "" && !u.pan.loadingS {
		u.loadPantheonSites() // for the command box's suggestions
	}
	var siteNames []string
	for _, ps := range u.pan.sites {
		siteNames = append(siteNames, ps.Name)
	}
	cmd := newCompleteEntry(func(text string) []string { return terminusSuggest(text, siteNames) })
	cmd.SetPlaceHolder("Start typing: site, env, backup, remote:wp...")
	cmd.SetText(u.pan.cmd)
	cmd.OnChanged = func(t string) { u.pan.cmd = t; cmd.refreshList() }
	run := widget.NewButtonWithIcon("Run", theme.MediaPlayIcon(), nil)
	run.OnTapped = func() {
		text := strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(cmd.Text), "terminus "))
		if text == "" {
			text = "site:list"
		}
		if strings.Contains(text, "SITE") || strings.Contains(text, ".ENV") {
			dialog.ShowInformation("Fill in the site", "Replace SITE (and ENV) first; the list under the box offers your sites.", u.win)
			return
		}
		u.runLive("terminus "+shorten(text, 50), false, "forgesites terminus "+text+" --no-interaction </dev/null")
	}
	cmd.onRun = func(string) { run.OnTapped() }
	if !st.LoggedIn {
		run.Disable()
	}
	cmdRows := []fyne.CanvasObject{
		container.NewBorder(nil, nil, container.NewVBox(widget.NewLabel("terminus")), container.NewVBox(run), container.NewVBox(cmd, cmd.Box())),
		muted("Suggestions show as you type: Up/Down and Enter or Tab take one, and SITE and ENV then offer your sites and dev, test, live. Commands that ask for confirmation need --yes. In a WSL terminal, terminus works too."),
	}

	refresh := widget.NewButtonWithIcon("", theme.ViewRefreshIcon(), func() { u.pan.status = nil; u.pan.sites = nil; u.loadPantheon() })
	refresh.Importance = widget.LowImportance
	return pageLayout("Pantheon", intro, refresh,
		section("Terminus", termRows...),
		section("Accounts", loginRows...),
		section("Run a command", cmdRows...),
	)
}

// keyDialog picks an account's SSH key: one in ~/.ssh or a new one, then
// adds it to that account (switching to it first).
func (u *ui) keyDialog(a panAccount) {
	go func() {
		out, err := wsl("forgesites pantheon keys --json")
		var keys []string
		if err == nil {
			_ = json.Unmarshal([]byte(out), &keys)
		}
		fyne.Do(func() { u.showKeyDialog(a, keys) })
	}()
}

const newKey = "Create a new key for this account"

func (u *ui) showKeyDialog(a panAccount, keys []string) {
	opts := append([]string{}, keys...)
	if a.SSHKey != "" && !slices.Contains(opts, a.SSHKey) {
		opts = append([]string{a.SSHKey}, opts...)
	}
	opts = append(opts, newKey)
	pick := widget.NewRadioGroup(opts, nil)
	pick.Required = true
	if a.SSHKey != "" {
		pick.SetSelected(a.SSHKey)
	} else {
		pick.SetSelected(newKey)
	}
	text := "Each Pantheon account has its own SSH key, used for its file pulls and pushes and its remote commands. Pick the key that belongs to " + a.Email + "."
	if !a.Active {
		text += " ForgeSites switches to this account to add the key to it."
	}
	d := dialog.NewCustomConfirm("SSH key for "+a.Email, "Use and Add", "Cancel",
		container.NewVBox(muted(text), pick), func(ok bool) {
			if !ok {
				return
			}
			choice := pick.Selected
			if choice == newKey {
				choice = "new"
			}
			script := "forgesites pantheon use-key " + shq(a.Email) + " " + shq(choice) + " && forgesites pantheon key"
			if !a.Active {
				script = "forgesites pantheon login " + shq("--email="+a.Email) + " && " + script
			}
			u.runLive("SSH key for "+a.Email, false, script, u.afterPantheon)
		}, u.win)
	d.Resize(fyne.NewSize(600, 0))
	d.Show()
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
				"forgesites pantheon prepare && runuser -l "+shq(user)+" -c "+shq("forgesites pantheon install"), u.afterPantheon)
		})
	}()
}

// pantheonSection is the Pantheon part of a site's details.
func (u *ui) pantheonSection(s api.SiteView) fyne.CanvasObject {
	st := u.pan.status
	goPage := widget.NewButton("Open Pantheon Page", func() { u.goTo("Pantheon") })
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

	unlink := widget.NewButton("Change", func() {
		u.call("POST", "/v1/sites/"+s.Name+"/pantheon", map[string]string{"site": ""})
	})
	unlink.Importance = widget.LowImportance
	// Each button asks for its environment; Push never offers live.
	pull := widget.NewButtonWithIcon("Pull...", theme.DownloadIcon(), func() { u.syncPick(s, "pull") })
	pull.Importance = widget.HighImportance
	push := widget.NewButtonWithIcon("Push...", theme.UploadIcon(), func() { u.syncPick(s, "push") })
	if u.runningJob(s.Name) != nil {
		pull.Disable()
		push.Disable()
	}
	dash, _ := url.Parse("https://dashboard.pantheon.io/sites")
	// The environments Pull and Push offer, kept between starts; Refresh asks
	// Pantheon again (a new multidev, one that was deleted).
	envText := "Not fetched yet: Pull or Push fetches them"
	if envs := u.envsFor(s.Pantheon); len(envs) > 0 {
		envText = strings.Join(envs, ", ")
	}
	envLabel := widget.NewLabel(envText)
	envLabel.Wrapping = fyne.TextWrapWord
	envLabel.Alignment = fyne.TextAlignTrailing
	var refresh *widget.Button
	refresh = widget.NewButtonWithIcon("Refresh Environments", theme.ViewRefreshIcon(), func() {
		refresh.Disable()
		envLabel.SetText("Asking Pantheon...")
		u.loadEnvs(s.Pantheon, func(envs []string) {
			refresh.Enable()
			if envs == nil {
				envLabel.SetText("Couldn't reach Pantheon. Still offering: " + strings.Join(u.envsFor(s.Pantheon), ", "))
				return
			}
			envLabel.SetText(strings.Join(envs, ", "))
		})
	})
	refresh.Importance = widget.LowImportance
	body := []fyne.CanvasObject{
		kv("Site", container.NewHBox(widget.NewLabel(s.Pantheon), unlink)),
		// Not kv: its value sits in an HBox, which gives a wrapping label no
		// width, so the text wrapped one letter per line (0.22.6).
		container.NewBorder(nil, nil, widget.NewLabel("Environments"), container.NewCenter(refresh), envLabel),
		container.NewHBox(pull, push, widget.NewHyperlink("Pantheon dashboard", dash)),
	}
	if r := u.jobRow(s.Name, pantheonJob); r != nil {
		body = append(body, r)
	}
	return section("Pantheon", body...)
}

// syncDialog asks what to pull or push, then runs it in a live window.
func (u *ui) syncDialog(s api.SiteView, verb, env string) {
	if env == "" {
		return
	}
	target := s.Pantheon + "." + env
	if j := u.runningJob(s.Name); j != nil {
		u.showJob(*j)
		return
	}
	if verb == "push" && env == "live" {
		dialog.ShowInformation("Not to live", "ForgeSites never pushes to live. Push to dev, test or a multidev, then deploy from Pantheon.", u.win)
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
		u.startSync(s, verb, env, db.Checked, files.Checked, backup.Checked)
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
			out, err := wslInput("forgesites pantheon login", t+"\n")
			fyne.Do(u.afterPantheon)
			return out, err
		})
	}, u.win)
	d.Resize(fyne.NewSize(560, 220))
	d.Show()
}
