//go:build demo

package main

// Draws the places in a real window (GLFW), for screenshots on Linux:
//
//	xvfb-run -a go test -tags demo -run XXX . -args <folder>
//
// TestMain runs the app on the main thread, as GLFW needs.

import (
	"flag"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/app"
	"fyne.io/fyne/v2/container"
)

func TestMain(m *testing.M) {
	flag.Parse()
	dir := flag.Arg(0)
	a := app.NewWithID("agency.blacksmith.forgesites.demo")
	a.Settings().SetTheme(siteTheme{})
	w := a.NewWindow("ForgeSites")
	u := &ui{app: a, win: w, content: container.NewStack(), last: "x"}
	u.initPages()
	u.st = fakeStatus()
	u.sites = fakeSites()
	w.SetContent(u.shell())
	w.Resize(fyne.NewSize(1100, 720))
	u.show(0)
	go func() {
		time.Sleep(time.Second)
		for _, s := range shotList {
			fyne.DoAndWait(func() {
				if s.svc != "" {
					u.selectedService = s.svc
				}
				u.siteTab = s.tab
				u.goTo(s.page)
			})
			time.Sleep(400 * time.Millisecond)
			// The X server's picture: Capture reads GL, which Xvfb leaves blank.
			_ = exec.Command("import", "-window", "root", filepath.Join(dir, s.file+".png")).Run()
		}
		fyne.DoAndWait(func() { u.goTo("Home"); u.palette() })
		time.Sleep(400 * time.Millisecond)
		_ = exec.Command("import", "-window", "root", filepath.Join(dir, "palette.png")).Run()
		fyne.Do(a.Quit)
	}()
	w.ShowAndRun()
	os.Exit(0)
}
