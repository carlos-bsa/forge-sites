package main

import (
	"fmt"
	"io"
	"net/http"
	"os/exec"
	"strings"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/widget"
)

// checkWeb asks Windows' 127.0.0.1:port for a .test name no site uses. When
// SiteMan's web server in WSL answers, it says "No SiteMan site answers";
// anything else means another program on Windows holds the port (Lando's
// proxy, IIS, XAMPP...), and every .test page goes there instead.
func checkWeb(port int, tld string) string {
	req, err := http.NewRequest("GET", fmt.Sprintf("http://127.0.0.1:%d/", port), nil)
	if err != nil {
		return ""
	}
	req.Host = "siteman-check." + tld
	c := &http.Client{Timeout: 3 * time.Second, Transport: &http.Transport{Proxy: nil}}
	resp, err := c.Do(req)
	if err != nil {
		return fmt.Sprintf("Nothing answers .%s pages on port %d. SiteMan's web server in WSL isn't reachable from Windows.", tld, port)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
	if strings.Contains(string(body), "No SiteMan site answers") {
		return ""
	}
	who := resp.Header.Get("Server")
	if who == "" && strings.Contains(string(body), "404 page not found") {
		who = "probably Lando's proxy (Traefik)"
	}
	if who == "" {
		who = "unknown"
	}
	return fmt.Sprintf("Another program on Windows is answering .%s pages on port %d (%s), so your browser never reaches SiteMan. Stop it and the sites and mailpit.%s work.", tld, port, who, tld)
}

// webBanner warns about checkWeb's finding, with a fix when SiteMan knows one.
func (u *ui) webBanner() []fyne.CanvasObject {
	if u.webProblem == "" {
		return nil
	}
	l := widget.NewLabel(u.webProblem)
	l.Wrapping = fyne.TextWrapWord
	l.Importance = widget.DangerImportance
	items := []fyne.CanvasObject{l}
	if stop := u.stopLandoButton(); stop != nil {
		items = append(items, container.NewHBox(stop))
	}
	return []fyne.CanvasObject{group(items...)}
}

// stopLandoButton runs `lando poweroff`, or is nil when Lando isn't installed.
func (u *ui) stopLandoButton() *widget.Button {
	lando, err := exec.LookPath("lando")
	if err != nil {
		return nil
	}
	stop := widget.NewButton("Stop Lando", func() {
		dialog.ShowConfirm("Stop Lando?", "Stops every Lando app and its proxy, which is holding the .test port. Start them again from LandoMan when you need them.", func(ok bool) {
			if !ok {
				return
			}
			u.runLong("Stopping Lando", func() (string, error) {
				cmd := exec.Command(lando, "poweroff")
				hideWindow(cmd)
				out, err := cmd.CombinedOutput()
				return string(out), err
			})
		}, u.win)
	})
	stop.Importance = widget.HighImportance
	return stop
}
