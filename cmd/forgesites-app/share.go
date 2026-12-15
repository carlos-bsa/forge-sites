package main

import (
	"crypto/rand"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	"github.com/skip2/go-qrcode"

	"forgesites/internal/api"
	"forgesites/internal/share"
)

// Sharing a site with people outside the team: the daemon opens a Cloudflare
// quick tunnel and gives back a public https address.

// siteShare is the site's running share, or nil.
func (u *ui) siteShare(site string) *api.Share {
	for i := range u.st.Shares {
		if u.st.Shares[i].Site == site {
			return &u.st.Shares[i]
		}
	}
	return nil
}

var shareTimes = []struct {
	label string
	hours int
}{{"1 hour", 1}, {"2 hours", 2}, {"8 hours", 8}, {"1 day", 24}, {"Until I stop it", 0}}

// shareDialog asks how to share the site, then starts it.
func (u *ui) shareDialog(s api.SiteView) {
	if !u.served() {
		dialog.ShowInformation("Turn on the web server", "Sharing needs ForgeSites' web server and PHP on. Turn them on on Home first.", u.win)
		return
	}
	usePass := widget.NewCheck("Ask for a password", nil)
	pass := widget.NewEntry()
	pass.SetText(randomPassword())
	pass.Disable()
	usePass.OnChanged = func(on bool) {
		if on {
			pass.Enable()
		} else {
			pass.Disable()
		}
	}
	usePass.SetChecked(true)
	var labels []string
	for _, t := range shareTimes {
		labels = append(labels, t.label)
	}
	length := widget.NewRadioGroup(labels, nil)
	length.Horizontal = true
	length.Required = true
	length.SetSelected("8 hours")

	intro := muted("Anyone with the link can open " + s.Name + " from anywhere, through Cloudflare (free, no account). " +
		"It gets a random https address that ends when sharing stops. Only this site is reachable; your database and files stay here, " +
		"and ForgeSites changes nothing in them.")
	extra := ""
	if s.Multisite {
		extra = "Multisite: the main site and subdirectory subsites work; subdomain subsites stay local."
	}
	form := container.NewVBox(intro,
		container.NewBorder(nil, nil, usePass, nil, pass),
		muted("Visitors type any user name and this password."),
		widget.NewLabelWithStyle("Stop sharing after", fyne.TextAlignLeading, fyne.TextStyle{Bold: true}), length)
	if extra != "" {
		form.Add(muted(extra))
	}
	d := dialog.NewCustomConfirm("Share "+s.Name, "Start Sharing", "Cancel", form, func(ok bool) {
		if !ok {
			return
		}
		req := api.ShareRequest{}
		if usePass.Checked {
			req.Password = strings.TrimSpace(pass.Text)
			if req.Password == "" {
				dialog.ShowInformation("Password", "Type a password, or untick \"Ask for a password\".", u.win)
				return
			}
		}
		for _, t := range shareTimes {
			if t.label == length.Selected {
				req.Hours = t.hours
			}
		}
		u.startShare(s, req)
	}, u.win)
	d.Resize(fyne.NewSize(560, 380))
	d.Show()
}

func (u *ui) startShare(s api.SiteView, req api.ShareRequest) {
	bar := widget.NewProgressBarInfinite()
	wait := dialog.NewCustomWithoutButtons("Sharing "+s.Name, container.NewVBox(
		muted("Opening a tunnel through Cloudflare. The first time, ForgeSites also downloads Cloudflare's small tunnel program."), bar), u.win)
	wait.Resize(fyne.NewSize(460, 140))
	wait.Show()
	go func() {
		u.mu.Lock()
		c := u.client
		u.mu.Unlock()
		var sh api.Share
		err := fmt.Errorf("ForgeSites isn't running in WSL")
		if c != nil {
			long := *c // the first share downloads cloudflared and waits for Cloudflare
			long.HTTP = &http.Client{Timeout: 4 * time.Minute, Transport: c.HTTP.Transport}
			err = long.Do("POST", "/v1/sites/"+s.Name+"/share", req, &sh)
		}
		fyne.Do(func() {
			wait.Hide()
			if err != nil {
				dialog.ShowError(err, u.win)
				return
			}
			u.showShared(sh)
		})
		u.refresh()
	}()
}

// phoneLink is the share address for the QR code: with a password, it
// carries it, so the phone gets in without typing it.
func phoneLink(sh api.Share) string {
	if sh.Password == "" {
		return sh.URL
	}
	return sh.URL + "/?" + share.KeyParam + "=" + url.QueryEscape(sh.Password)
}

// shareQR is the phone link as a QR code (nil if it can't be made).
func shareQR(sh api.Share) *canvas.Image {
	png, err := qrcode.Encode(phoneLink(sh), qrcode.Medium, 400)
	if err != nil {
		return nil
	}
	img := canvas.NewImageFromResource(fyne.NewStaticResource("share-qr.png", png))
	img.FillMode = canvas.ImageFillContain
	img.ScaleMode = canvas.ImageScalePixels
	return img
}

// showShared shows the public address with Copy buttons.
func (u *ui) showShared(sh api.Share) {
	link := widget.NewEntry()
	link.SetText(sh.URL)
	var copyLink, copyAll *widget.Button
	copyLink = widget.NewButtonWithIcon("Copy Link", theme.ContentCopyIcon(), func() { u.copyText(copyLink, sh.URL) })
	copyLink.Importance = widget.HighImportance
	rows := []fyne.CanvasObject{container.NewBorder(nil, nil, nil, copyLink, link)}
	msg := sh.URL
	if sh.Password != "" {
		rows = append(rows, u.copyKV("Password", sh.Password))
		msg += "\nPassword: " + sh.Password + " (any user name)"
	}
	copyAll = widget.NewButtonWithIcon("Copy Link and Password", theme.ContentCopyIcon(), func() { u.copyText(copyAll, msg) })
	if sh.Password != "" {
		rows = append(rows, container.NewHBox(copyAll))
	}
	rows = append(rows, muted(shareUntil(sh)+" Stop it any time on the site's page."))
	open := widget.NewButton("Open", func() { _ = openPath(sh.URL) })
	rows = append(rows, container.NewHBox(open))
	body := container.NewVBox(rows...)
	var content fyne.CanvasObject = body
	if img := shareQR(sh); img != nil {
		qrNote := muted("Scan with your phone's camera to open it" + map[bool]string{true: " (no password to type).", false: "."}[sh.Password != ""])
		qrNote.Alignment = fyne.TextAlignCenter
		content = container.NewBorder(nil, nil, nil,
			container.NewVBox(container.NewGridWrap(fyne.NewSize(200, 200), img), container.NewGridWrap(fyne.NewSize(200, 60), qrNote)), body)
	}
	d := dialog.NewCustom(sh.Site+" is shared", "Done", content, u.win)
	d.Resize(fyne.NewSize(780, 320))
	d.Show()
}

func shareUntil(sh api.Share) string {
	if sh.Until.IsZero() {
		return "Shared until you stop it."
	}
	return "Stops by itself at " + sh.Until.Local().Format("3:04 PM") + dayNote(sh.Until) + "."
}

func dayNote(t time.Time) string {
	now := time.Now()
	y1, m1, d1 := now.Date()
	y2, m2, d2 := t.Local().Date()
	if y1 == y2 && m1 == m2 && d1 == d2 {
		return ""
	}
	return " on " + t.Local().Format("Mon Jan 2")
}

// shareRow is the Overview line of a shared site.
func (u *ui) shareRow(s api.SiteView) fyne.CanvasObject {
	sh := u.siteShare(s.Name)
	if sh == nil {
		return nil
	}
	var copyBtn *widget.Button
	copyBtn = widget.NewButtonWithIcon("Copy Link", theme.ContentCopyIcon(), func() { u.copyText(copyBtn, sh.URL) })
	details := widget.NewButton("Details", func() { u.showShared(*sh) })
	stop := widget.NewButton("Stop Sharing", func() { u.call("DELETE", "/v1/sites/"+s.Name+"/share", nil) })
	detail := sh.URL
	if sh.Password != "" {
		detail += " · password"
	}
	return group(row("Shared on the internet", detail+" · "+strings.TrimSuffix(shareUntil(*sh), "."), copyBtn, details, stop))
}

// randomPassword is an easy-to-read password for a share.
func randomPassword() string {
	const letters = "abcdefghjkmnpqrstuvwxyz23456789"
	b := make([]byte, 10)
	_, _ = rand.Read(b)
	for i := range b {
		b[i] = letters[int(b[i])%len(letters)]
	}
	return string(b[:5]) + "-" + string(b[5:])
}
