package main

import (
	"fmt"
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

// Redis and Elasticsearch: one server each for every site, off until you
// turn them on. Each site gets its own Redis database and key prefix, and
// its own index prefix, written into its local config while they run.

// extraService describes one of them for the app.
type extraService struct {
	key, name string
	st        api.Service
	on        bool
}

func (u *ui) redisSvc() extraService {
	return extraService{"redis", "Redis", u.st.Redis, u.st.Parts.Redis}
}

func (u *ui) searchSvc() extraService {
	return extraService{"search", "Elasticsearch", u.st.Search, u.st.Parts.Search}
}

// state is a short line: "7.0.15 · port 6379", "Starting", "Off"...
func (s extraService) state() (string, cardState) {
	switch {
	case !s.st.Installed && !s.on:
		return "Off · not installed", cardOff
	case !s.st.Installed:
		return "Not installed", cardBad
	case !s.on:
		return "Off", cardOff
	case s.st.Ready:
		return fmt.Sprintf("%s · port %d", s.st.Version, s.st.Port), cardOK
	case s.st.Running:
		return "Starting...", cardOK
	}
	return "Not running", cardBad
}

// serviceButton turns Redis or Elasticsearch on (installing it first when
// needed) or off.
func (u *ui) serviceButton(s extraService) fyne.CanvasObject {
	if s.on {
		b := widget.NewButton("Turn Off", func() { u.setParts(map[string]bool{s.key: false}, nil) })
		b.Importance = widget.LowImportance
		return b
	}
	b := widget.NewButton("Turn On", func() { u.turnOnService(s) })
	b.Importance = widget.HighImportance
	return b
}

func (u *ui) turnOnService(s extraService) {
	if s.st.Installed {
		u.setParts(map[string]bool{s.key: true}, nil)
		return
	}
	switch s.key {
	case "redis":
		dialog.ShowConfirm("Install Redis?", "SiteMan installs Ubuntu's Redis in WSL (about 2 MB) with the phpredis extension for your PHP versions, and then turns it on. Ubuntu's own Redis service is switched off so SiteMan can run it.", func(ok bool) {
			if ok {
				u.runLive("Installing Redis", true, "siteman redis install", func() {
					u.reloadPHP() // loads the phpredis extension just installed
					u.setParts(map[string]bool{"redis": true}, nil)
				})
			}
		}, u.win)
	case "search":
		u.installSearch(true)
	}
}

// installSearch asks which Elasticsearch line to download, then installs
// it (and turns it on when on is set).
func (u *ui) installSearch(on bool) {
	var labels []string
	byLabel := map[string]string{}
	for _, l := range []struct{ major, label string }{
		{"8", "Elasticsearch 8 (ElasticPress 4 and 5)"},
		{"7", "Elasticsearch 7.17 (older ElasticPress, older hosts)"},
	} {
		labels = append(labels, l.label)
		byLabel[l.label] = l.major
	}
	radio := widget.NewRadioGroup(labels, nil)
	radio.Required = true
	radio.SetSelected(labels[0])
	body := container.NewVBox(
		muted("SiteMan downloads Elastic's own build into WSL (about 600 MB, with its Java). It runs only while it's on, using about 1 GB of memory."),
		radio,
		muted("Pick the version your host uses. ElasticPress works with both."),
	)
	dialog.ShowCustomConfirm("Install Elasticsearch", "Install", "Cancel", body, func(ok bool) {
		major := byLabel[radio.Selected]
		if !ok || major == "" {
			return
		}
		script := "siteman search install " + major
		if on {
			script += " && siteman parts search=on"
		}
		u.runLive("Installing Elasticsearch", false, script)
	}, u.win)
}

// serviceCard is the Home card.
func (u *ui) serviceCard(s extraService) fyne.CanvasObject {
	detail, state := s.state()
	return stateCard(s.name, detail, state, u.serviceButton(s))
}

// serviceProblems are Home's banners for a part that is on but not working.
func (u *ui) serviceProblems() []problem {
	var out []problem
	open := func(key string) fyne.CanvasObject {
		return widget.NewButton("Open Services", func() {
			u.selectedService = key
			u.nav.Select(u.pageIndex("Services"))
		})
	}
	for _, s := range []extraService{u.redisSvc(), u.searchSvc()} {
		switch {
		case !s.on:
		case !s.st.Installed:
			b := widget.NewButtonWithIcon("Install", theme.DownloadIcon(), func() { u.turnOnService(s) })
			b.Importance = widget.HighImportance
			out = append(out, problem{s.name + " isn't installed", "It's turned on, but SiteMan has nothing to run yet.", b})
		case !s.st.Running && s.st.Error != "":
			action := open(s.key)
			if s.key == "redis" && strings.Contains(s.st.Error, "taken by another Redis") {
				b := widget.NewButton("Fix", func() { u.runLive("Switching off Ubuntu's Redis", true, "siteman redis install") })
				b.Importance = widget.HighImportance
				action = b
			}
			out = append(out, problem{s.name + " isn't running", shorten(s.st.Error, 160), action})
		}
	}
	return out
}

// extraServiceDetail is the Services page for Redis or Elasticsearch.
func (u *ui) extraServiceDetail(s extraService) []fyne.CanvasObject {
	detail, _ := s.state()
	head := container.NewBorder(nil, nil,
		container.NewHBox(dot(s.on && s.st.Ready), widget.NewLabelWithStyle(s.name, fyne.TextAlignLeading, fyne.TextStyle{Bold: true}), note(detail)),
		u.serviceButton(s))
	body := []fyne.CanvasObject{head}
	if s.key == "redis" {
		body = append(body, muted("One Redis for every site, off until you turn it on. Each site gets its own database number and key prefix, so flushing one site's cache leaves the others alone. WordPress gets them as WP_REDIS_* constants (Redis Object Cache) and, for Pantheon sites, CACHE_HOST and the rest (WP Redis)."))
	} else {
		body = append(body, muted("One Elasticsearch for every site, off until you turn it on (it takes about a minute to start and 1 GB of memory). Each site's indexes start with its own name. WordPress gets EP_HOST and EP_INDEX_PREFIX for ElasticPress."))
	}
	if s.st.Error != "" && s.on && !s.st.Running {
		e := widget.NewLabel(shorten(s.st.Error, 400))
		e.Importance = widget.DangerImportance
		e.Wrapping = fyne.TextWrapWord
		body = append(body, e)
	}
	if !s.st.Installed {
		return body
	}

	// How an outside tool connects (from Windows too: WSL passes localhost).
	conn := []fyne.CanvasObject{u.copyKV("Host", s.st.Host), u.copyKV("Port", fmt.Sprint(s.st.Port))}
	text := fmt.Sprintf("Host: %s\nPort: %d\n", s.st.Host, s.st.Port)
	if s.key == "search" {
		conn = append(conn, u.copyKV("URL", s.st.URL))
		text += "URL: " + s.st.URL + "\n"
	}
	conn = append(conn, kv("Login", widget.NewLabel("None (only this computer can reach it)")))
	text += "Login: none\n"
	var copyAll *widget.Button
	copyAll = widget.NewButtonWithIcon("Copy All", theme.ContentCopyIcon(), func() { u.copyText(copyAll, text) })
	copyAll.Importance = widget.LowImportance
	conn = append(conn, container.NewHBox(layout.NewSpacer(), copyAll))
	body = append(body, section("Connect a tool", conn...))
	if s.key == "redis" {
		body = append(body, muted("Navicat (Redis), RedisInsight or Another Redis Desktop Manager on Windows: a new Redis connection to these, no password. Each site's keys are in its own database number below."))
	} else {
		body = append(body, muted("Elasticvue or any Elasticsearch tool on Windows: the URL above, no login. Each site's indexes start with the prefix below."))
	}

	// Each site's own space.
	var rows []fyne.CanvasObject
	sites := append([]api.SiteView(nil), u.sites...)
	sort.Slice(sites, func(i, j int) bool { return sites[i].Name < sites[j].Name })
	for _, site := range sites {
		sv := site.Services
		if sv == nil {
			continue
		}
		switch {
		case s.key == "redis" && sv.RedisPrefix != "":
			rows = append(rows, u.copyKV(site.Name, fmt.Sprintf("database %d · prefix %s", sv.RedisDB, sv.RedisPrefix)))
		case s.key == "search" && sv.IndexPrefix != "":
			rows = append(rows, u.copyKV(site.Name, sv.IndexPrefix+"*"))
		}
	}
	if len(rows) > 0 {
		body = append(body, section("Sites", rows...))
	} else if !s.on {
		body = append(body, muted("Turn it on to give every site its settings."))
	}

	if s.key == "search" {
		var vrows []fyne.CanvasObject
		for _, v := range s.st.Versions {
			v := v
			var right fyne.CanvasObject
			if v == s.st.Version {
				right = badge("In use", colAccent)
			} else {
				right = widget.NewButton("Use", func() { u.call("POST", "/v1/search/version", map[string]string{"version": v}) })
			}
			vrows = append(vrows, container.NewBorder(nil, nil, widget.NewLabel("Elasticsearch "+v), container.NewCenter(right)))
		}
		other := widget.NewButtonWithIcon("Install Another Version", theme.DownloadIcon(), func() { u.installSearch(false) })
		other.Importance = widget.LowImportance
		vrows = append(vrows, container.NewHBox(layout.NewSpacer(), other))
		body = append(body, section("Versions", vrows...))
	}
	return body
}

// siteServiceRows are the site's Redis and Elasticsearch settings for its
// Database tab, nil when neither runs.
func (u *ui) siteServiceRows(s api.SiteView) []fyne.CanvasObject {
	sv := s.Services
	if sv == nil {
		return nil
	}
	var rows []fyne.CanvasObject
	if sv.RedisPrefix != "" {
		var flush *widget.Button
		flush = widget.NewButtonWithIcon("Flush Redis Cache", theme.DeleteIcon(), func() {
			u.call("POST", "/v1/sites/"+s.Name+"/redis/flush", nil)
			flush.SetIcon(theme.ConfirmIcon())
		})
		flush.Importance = widget.LowImportance
		rows = append(rows,
			u.copyKV("Redis", fmt.Sprintf("%s:%d", u.st.Redis.Host, u.st.Redis.Port)),
			u.copyKV("Redis database", fmt.Sprint(sv.RedisDB)),
			u.copyKV("Key prefix", sv.RedisPrefix),
			container.NewHBox(layout.NewSpacer(), flush))
	}
	if sv.IndexPrefix != "" {
		rows = append(rows,
			u.copyKV("Elasticsearch", u.st.Search.URL),
			u.copyKV("Index prefix", sv.IndexPrefix))
	}
	return rows
}

// reloadPHP restarts every running PHP-FPM, after an extension install.
func (u *ui) reloadPHP() {
	for _, p := range u.st.Procs {
		if v, ok := strings.CutPrefix(p.Name, "php"); ok && p.Running {
			u.call("POST", "/v1/php/"+v+"/reload", nil)
		}
	}
}

// leftoverProblems are Home's notes about removed sites whose database and
// snapshots are about to be deleted.
func (u *ui) leftoverProblems() []problem {
	var out []problem
	for _, l := range u.st.Leftovers {
		l := l
		var what []string
		if l.DB != "" {
			what = append(what, "its database "+l.DB)
		}
		if l.Snapshots > 0 {
			what = append(what, fmt.Sprintf("%d snapshot%s", l.Snapshots, plural(l.Snapshots)))
		}
		when := l.DeleteAt.Local().Format("Mon 3:04 PM")
		b := widget.NewButtonWithIcon("Delete Now", theme.DeleteIcon(), func() {
			dialog.ShowConfirm("Delete "+l.Site+"'s data now?", "Deletes "+strings.Join(what, " and ")+". There is no undo.", func(ok bool) {
				if ok {
					u.call("DELETE", "/v1/leftovers/"+l.Site, nil)
				}
			}, u.win)
		})
		out = append(out, problem{l.Site + "'s folder is gone",
			"SiteMan deletes " + strings.Join(what, " and ") + " on " + when + ". Put the folder back before then to keep them.", b})
	}
	return out
}
