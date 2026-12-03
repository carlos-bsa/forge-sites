package main

import (
	"fmt"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"
)

// mailPage is Mailpit: every email the sites send lands here, never out.
func (u *ui) mailPage() fyne.CanvasObject {
	if !u.connected() {
		return u.notConnected("Mail")
	}
	m := u.st.Mail
	intro := "Mailpit catches every email your sites send, so nothing reaches real inboxes. PHP's mail() is sent to it, and each WordPress site's local config points WP Mail SMTP at it too."
	if !m.Installed {
		install := widget.NewButtonWithIcon("Install Mailpit", theme.DownloadIcon(), func() {
			u.runLive("Installing Mailpit", false, "siteman mail install")
		})
		install.Importance = widget.HighImportance
		return pageLayout("Mail", intro, nil,
			group(row("Mailpit isn't installed", "", install),
				muted("About 15 MB from Mailpit's GitHub releases. Until it's installed, email from your sites fails instead of being sent.")))
	}
	state := "Not running"
	if m.Running {
		state = "Running"
	}
	var problem []fyne.CanvasObject
	if !m.Running && m.Error != "" {
		l := widget.NewLabelWithStyle(m.Error, fyne.TextAlignLeading, fyne.TextStyle{Monospace: true})
		l.Wrapping = fyne.TextWrapWord
		l.Importance = widget.DangerImportance
		problem = append(problem, section("Why it stopped", l))
	}
	inbox := m.URL
	if u.webProblem != "" && m.UIPort > 0 {
		inbox = fmt.Sprintf("http://localhost:%d", m.UIPort) // straight to Mailpit, past whatever holds port 80
	}
	open := widget.NewButtonWithIcon("Open Inbox", theme.MailComposeIcon(), func() { _ = openPath(inbox) })
	open.Importance = widget.HighImportance
	body := u.webBanner()
	body = append(body, section("Mailpit",
		container.NewBorder(nil, nil, container.NewHBox(dot(m.Running), widget.NewLabelWithStyle("Mailpit", fyne.TextAlignLeading, fyne.TextStyle{Bold: true})), widget.NewLabel(state)),
		kv("Inbox", widget.NewLabel(m.URL)),
		kv("SMTP", widget.NewLabel(m.SMTP+" (no login)")),
	))
	body = append(body, problem...)
	body = append(body, muted("Other apps can send to the SMTP address too. Mail is kept in SiteMan's data folder."))
	return pageLayout("Mail", intro, open, body...)
}
