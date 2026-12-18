package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/widget"
)

// First-run setup: everything a teammate needs, from the app, without a
// terminal. WSL steps that need root go through `wsl.exe -u root`, which asks
// for no password; the only prompts are one UAC prompt (the .test helper) and
// Windows' own confirmation for trusting the HTTPS certificate.

const (
	defaultPHP     = "8.3"
	defaultMariaDB = "10.6"
)

type step struct {
	name string
	run  func(log func(string)) error
}

func (u *ui) setupSteps() []step {
	return append(u.baseSteps(), u.toolSteps()...)
}

// baseSteps are WSL, the service, PHP, MariaDB, Mailpit and the Windows side;
// toolSteps (Terminus, Claude Code, nvm) come after them, so a failed
// download there never holds up the sites themselves.
func (u *ui) baseSteps() []step {
	return []step{
		{"WSL is installed", func(log func(string)) error {
			out, err := wslRun(true, "cat /etc/os-release | grep PRETTY_NAME")
			log(out)
			if err != nil {
				return errors.New("WSL isn't installed or has no Linux distro. In PowerShell: wsl --install -d Ubuntu-24.04, then open ForgeSites again")
			}
			if !strings.Contains(out, "Ubuntu") {
				return errors.New("ForgeSites needs Ubuntu as the default WSL distro (wsl --set-default <name>)")
			}
			return nil
		}},
		{"Install forgesites in WSL", func(log func(string)) error {
			src, err := bundled("forgesites")
			if err != nil {
				return err
			}
			out, err := wslRun(true, "install -m 755 \"$(wslpath -u "+shq(src)+")\" /usr/local/bin/forgesites && forgesites help | head -1")
			log(out)
			return err
		}},
		{"Turn on systemd in WSL", func(log func(string)) error {
			if _, err := wslRun(true, "test -d /run/systemd/system"); err == nil {
				log("already on")
				return nil
			}
			out, err := wslRun(true, "forgesites setup --enable-systemd")
			log(out)
			if err != nil {
				return err
			}
			log("restarting WSL (this closes open WSL windows)")
			if err := restartWSL(); err != nil {
				return err
			}
			for i := 0; i < 30; i++ {
				if _, err := wslRun(true, "test -d /run/systemd/system"); err == nil {
					log("systemd is running")
					return nil
				}
				time.Sleep(2 * time.Second)
			}
			return errors.New("systemd didn't start after restarting WSL; run `wsl --shutdown` and try again")
		}},
		{"Run ForgeSites as a service", func(log func(string)) error {
			name, err := wsl("id -un")
			if err != nil {
				return err
			}
			out, err := wslRun(true, "forgesites setup --for "+shq(strings.TrimSpace(name)))
			log(out)
			return err
		}},
		{"PHP (your current default)", func(log func(string)) error {
			// The version Ubuntu's php points at, else 8.3; install its FPM if missing.
			script := `v=$(readlink -f /usr/bin/php 2>/dev/null | sed -n 's/.*php\([0-9]*\.[0-9]*\)$/\1/p'); v=${v:-` + defaultPHP + `}; ` +
				`if [ -x /usr/sbin/php-fpm$v ]; then echo "PHP $v is ready"; else echo "Installing PHP $v"; forgesites php install $v; fi`
			out, err := wslRun(true, script)
			log(tail(out, 8))
			return err
		}},
		{"MariaDB", func(log func(string)) error {
			// One MariaDB for every site: Ubuntu's own if there is one (the
			// service step gave ForgeSites a user in it), else one ForgeSites runs.
			out, _ := wslRun(false, "forgesites db list")
			for _, l := range strings.Split(out, "\n") {
				if f := strings.Split(l, "\t"); len(f) >= 2 && (f[1] == "system" || f[1] == "downloaded") {
					log("MariaDB " + f[0] + " (" + map[string]string{"system": "Ubuntu's", "downloaded": "run by ForgeSites"}[f[1]] + ")")
					return nil
				}
			}
			v, ok := u.askMariaDB()
			if !ok {
				return errors.New("no MariaDB picked; press Try again to choose a version")
			}
			log("Installing MariaDB " + v + " (about 80 MB from mariadb.org)")
			out, err := wslRun(false, "forgesites db install "+shq(v)+" && forgesites db use "+shq(v))
			log(tail(out, 4))
			return err
		}},
		{"Mailpit (catches your sites' email)", func(log func(string)) error {
			if out, _ := wslRun(false, "forgesites mail"); strings.Contains(out, "Inbox:") {
				log("already installed")
				return nil
			}
			out, err := wslRun(false, "forgesites mail install")
			log(tail(out, 3))
			return err
		}},
		{".test names in Windows (asks for admin)", func(log func(string)) error {
			return installHelper()
		}},
		{"Trust HTTPS for .test sites", func(log func(string)) error {
			if err := u.waitConnected(30 * time.Second); err != nil {
				return err
			}
			pem, err := u.getRaw("/v1/ca")
			if err != nil {
				log("skipped: the certificate appears with the first HTTPS site; trust it later from Setup")
				return nil
			}
			return trustCA(pem)
		}},
	}
}

// askMariaDB asks which MariaDB version to install when WSL has none, and
// waits for the answer. Safe from any goroutine but the UI's.
func (u *ui) askMariaDB() (string, bool) {
	ch := make(chan string, 1)
	fyne.Do(func() {
		sel := widget.NewSelect(mariadbVersions, nil)
		sel.SetSelected(defaultMariaDB)
		items := []*widget.FormItem{
			widget.NewFormItem("Version", sel),
			widget.NewFormItem("", widget.NewLabel("Every site will use it. Pantheon sites run 10.4 or 10.6.")),
		}
		d := dialog.NewForm("Which MariaDB should ForgeSites install?", "Install", "Cancel", items, func(ok bool) {
			if ok && sel.Selected != "" {
				ch <- sel.Selected
			} else {
				ch <- ""
			}
		}, u.win)
		d.Resize(fyne.NewSize(460, 220))
		d.Show()
	})
	v := <-ch
	return v, v != ""
}

// setupPage shows the setup checklist and runs it on Start.
func (u *ui) setupPage() fyne.CanvasObject {
	if u.setupView == nil {
		u.setupView = u.buildSetup()
	}
	return u.setupView
}

func (u *ui) buildSetup() fyne.CanvasObject {
	steps := u.setupSteps()
	marks := make([]*widget.Label, len(steps))
	var rows []fyne.CanvasObject
	for i, s := range steps {
		marks[i] = widget.NewLabel("○  " + s.name)
		rows = append(rows, marks[i])
	}
	logBox := widget.NewMultiLineEntry()
	logBox.TextStyle = fyne.TextStyle{Monospace: true}
	logBox.SetMinRowsVisible(10)
	start := widget.NewButton("Start", nil)
	start.Importance = widget.HighImportance
	start.OnTapped = func() {
		start.Disable()
		logBox.SetText("")
		go func() {
			ok := true
			for i, s := range steps {
				fyne.Do(func() { marks[i].SetText("✱  " + s.name) })
				err := s.run(func(text string) {
					text = strings.TrimSpace(text)
					if text != "" {
						fyne.Do(func() { logBox.SetText(strings.TrimSpace(logBox.Text + "\n" + text)) })
					}
				})
				if err != nil {
					ok = false
					fyne.Do(func() {
						marks[i].SetText("✗  " + s.name)
						logBox.SetText(strings.TrimSpace(logBox.Text + "\n" + s.name + ": " + err.Error()))
						start.SetText("Try again")
						start.Enable()
					})
					break
				}
				fyne.Do(func() { marks[i].SetText("✓  " + s.name) })
			}
			if ok {
				fyne.Do(func() {
					logBox.SetText(strings.TrimSpace(logBox.Text + "\nAll set. Sites in /var/www/websites open as <folder>.test."))
					start.SetText("Run again")
					start.Enable()
				})
				u.refresh()
				fyne.Do(func() { u.afterPantheon(); u.afterAI(); u.afterNode() })
			}
		}()
	}
	ca := widget.NewButton("Trust HTTPS certificate again", func() {
		go func() {
			pem, err := u.getRaw("/v1/ca")
			if err == nil {
				err = trustCA(pem)
			}
			fyne.Do(func() {
				if err != nil {
					dialog.ShowError(err, u.win)
				} else {
					dialog.ShowInformation("HTTPS", "Done. Restart your browser.", u.win)
				}
			})
		}()
	})
	doctor := widget.NewButton("Check everything", func() {
		u.runLong("forgesites doctor", func() (string, error) { return forgesitesCmd("doctor") })
	})
	return pageLayout("Setup",
		"Sets up WSL and Windows for local sites. Safe to run again: finished steps are skipped. You'll see one admin prompt and one certificate prompt.",
		nil,
		group(rows...),
		container.NewHBox(start, ca, doctor),
		logBox,
		section("Remove ForgeSites",
			row("Uninstall ForgeSites", "Removes it from WSL and Windows. Sites and databases stay.",
				widget.NewButton("Uninstall...", u.uninstall))),
	)
}

// waitConnected waits for the daemon's API to answer.
func (u *ui) waitConnected(timeout time.Duration) error {
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		u.refresh()
		if u.client != nil {
			return nil
		}
		time.Sleep(2 * time.Second)
	}
	return errors.New("ForgeSites didn't start in WSL; see Setup > Check everything")
}

// bundled finds a file shipped next to ForgeSites.exe.
func bundled(name string) (string, error) {
	self, err := os.Executable()
	if err != nil {
		return "", err
	}
	p := filepath.Join(filepath.Dir(self), name)
	if _, err := os.Stat(p); err != nil {
		return "", fmt.Errorf("%s should be next to ForgeSites.exe; unzip the whole ForgeSites folder", name)
	}
	return p, nil
}

func tail(s string, n int) string {
	lines := strings.Split(strings.TrimSpace(s), "\n")
	if len(lines) > n {
		lines = lines[len(lines)-n:]
	}
	return strings.Join(lines, "\n")
}
