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
// ForgeSites' web server in WSL answers, it says "No ForgeSites site answers";
// anything else means another program on Windows holds the port (Lando's
// proxy, IIS, XAMPP...), and every .test page goes there instead.
func checkWeb(port int, tld string) string {
	req, err := http.NewRequest("GET", fmt.Sprintf("http://127.0.0.1:%d/", port), nil)
	if err != nil {
		return ""
	}
	req.Host = "forgesites-check." + tld
	c := &http.Client{Timeout: 3 * time.Second, Transport: &http.Transport{Proxy: nil}}
	resp, err := c.Do(req)
	if err != nil {
		return fmt.Sprintf("Nothing answers .%s pages on port %d. ForgeSites' web server in WSL isn't reachable from Windows.", tld, port)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
	// An older daemon still says SiteMan.
	if strings.Contains(string(body), "No ForgeSites site answers") || strings.Contains(string(body), "No SiteMan site answers") {
		return ""
	}
	who := resp.Header.Get("Server")
	if who == "" && strings.Contains(string(body), "404 page not found") {
		who = "probably Lando's proxy (Traefik)"
	}
	if who == "" {
		who = "unknown"
	}
	return fmt.Sprintf("Another program on Windows is answering .%s pages on port %d (%s), so your browser never reaches ForgeSites. Stop it and the sites and mailpit.%s work.", tld, port, who, tld)
}

// webBanner warns about checkWeb's finding, with a fix when ForgeSites knows one.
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
	winLando, _ := exec.LookPath("lando") // Lando installed on Windows
	if len(u.st.Lando) == 0 && winLando == "" {
		return nil
	}
	stop := widget.NewButton("Power Off Lando", func() {
		dialog.ShowConfirm("Power off Lando?", "Stops every Lando app and its proxy, like lando poweroff. Their files and databases stay; start them again with Lando or LandoMan when you need them.", func(ok bool) {
			if !ok {
				return
			}
			u.runLong("Powering off Lando", func() (string, error) {
				if len(u.st.Lando) > 0 {
					// Lando's containers, through Docker in WSL.
					if err := u.apiDo("POST", "/v1/lando/poweroff", map[string]string{}, nil); err != nil {
						return "", err
					}
					return "Lando is powered off.", nil
				}
				cmd := exec.Command(winLando, "poweroff")
				hideWindow(cmd)
				out, err := cmd.CombinedOutput()
				return string(out), err
			})
		}, u.win)
	})
	stop.Importance = widget.HighImportance
	return stop
}

// landoProblem is Home's banner while Lando apps are running.
func (u *ui) landoProblem() []problem {
	if len(u.st.Lando) == 0 {
		return nil
	}
	var apps []string
	for _, a := range u.st.Lando {
		if strings.HasPrefix(a, "landoproxy") {
			continue // Lando's own proxy
		}
		apps = append(apps, a)
	}
	detail := "Only Lando's proxy is up."
	if len(apps) > 0 {
		detail = "Running: " + strings.Join(apps, ", ") + "."
	}
	detail += " ForgeSites doesn't need it, and its proxy can hold ports 80 and 443. Import a Lando site's database first (site > Database > Import Database), then power it off."
	return []problem{{"Lando is running", detail, u.stopLandoButton()}}
}
