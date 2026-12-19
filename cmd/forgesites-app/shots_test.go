package main

import (
	"image"
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/test"

	"forgesites/internal/api"
	"forgesites/internal/project"
	"forgesites/internal/video"
)

// TestShots draws every place with made-up data into $FORGESITES_SHOTS, to
// look at the layout without Windows: FORGESITES_SHOTS=/tmp/shots go test -run Shots
func TestShots(t *testing.T) {
	dir := os.Getenv("FORGESITES_SHOTS")
	if dir == "" {
		t.Skip("set FORGESITES_SHOTS to a folder")
	}
	a := test.NewTempApp(t)
	a.Settings().SetTheme(siteTheme{})
	w := test.NewTempWindow(t, nil)
	u := &ui{app: a, win: w, content: container.NewStack(), last: "x"}
	u.initPages()
	u.st = fakeStatus()
	u.sites = fakeSites()
	u.video = videoState{status: &video.Status{Installed: true, Version: "6.1.1-3ubuntu5"}, file: `C:\Users\carlos\Videos\Website Hero Loop V1.webm`,
		lastOut: `C:\Users\carlos\Videos\vrad-ai-animation-1-optimized.mp4`, lastSaved: "48.2 MB -> 9.7 MB (79% smaller)"}
	w.SetContent(u.shell())
	w.Resize(fyne.NewSize(1100, 720))
	for _, s := range shotList {
		var img image.Image
		fyne.DoAndWait(func() {
			if s.svc != "" {
				u.selectedService = s.svc
			}
			u.siteTab = s.tab
			u.goTo(s.page)
			w.Canvas().Unfocus()
		})
		time.Sleep(100 * time.Millisecond)
		fyne.DoAndWait(func() { img = w.Canvas().Capture() })
		f, err := os.Create(filepath.Join(dir, s.file+".png"))
		if err != nil {
			t.Fatal(err)
		}
		_ = png.Encode(f, img)
		f.Close()
	}
}

var shotList = []struct{ file, page, svc, tab string }{
	{"home", "Home", "", ""},
	{"sites", "Sites", "", ""},
	{"sites-database", "Sites", "", "Database"},
	{"sites-hosting", "Sites", "", "Hosting"},
	{"sites-logs", "Sites", "", "Logs"},
	{"services-web", "Services", "web", ""},
	{"services-php", "PHP", "", ""},
	{"services-mariadb", "Services", "mariadb", ""},
	{"services-mail", "Mail", "", ""},
	{"hosting", "Pantheon", "", ""},
	{"hosting-wpe", "WP Engine", "", ""},
	{"tools-video", "Video", "", ""},
	{"settings", "General", "", ""},
	{"setup", "Setup", "", ""},
	{"about", "About", "", ""},
}

func fakeStatus() api.Status {
	return api.Status{
		Version:  api.Version,
		Settings: api.Settings{DefaultPHP: "8.3", MariaDB: "10.6", TLD: "test", HTTPPort: 80, HTTPSPort: 443, DNSPort: 53, ScanFolders: []string{"/var/www/websites"}},
		PHP:      []string{"8.1", "8.2", "8.3"},
		Procs: []api.ProcState{
			{Name: "caddy", Running: true}, {Name: "php8.1", Running: true}, {Name: "php8.2", Running: true}, {Name: "php8.3", Running: true}, {Name: "mailpit", Running: true},
		},
		Sites:         3,
		MariaDB:       []api.DBStatus{{Version: "10.6", Port: 3306, Default: true, Ready: true}},
		MariaDBSource: "system",
		Mail:          api.Mail{Installed: true, Running: true, URL: "http://mailpit.test", SMTP: "127.0.0.1:1025"},
		Parts:         api.Parts{Web: true, DNS: true, PHP: true, Mail: true},
		Adminer:       "http://db.test",
	}
}

func fakeSites() []api.SiteView {
	mk := func(name string, pan string) api.SiteView {
		return api.SiteView{Name: name, Path: "/var/www/websites/" + name, URL: "https://" + name + ".test",
			Domains: []string{name + ".test"}, Kind: project.WordPress, DB: name, Pantheon: pan, Secure: true}
	}
	return []api.SiteView{mk("acme-shop", "acme-shop"), mk("sandridge", "sandridge"), mk("blacksmith", "")}
}
