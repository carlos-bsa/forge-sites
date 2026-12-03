package main

import (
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
			group(row("Mailpit isn't installed", "About 15 MB from Mailpit's GitHub releases. Until it's installed, email from your sites fails instead of being sent."),
				container.NewHBox(install)))
	}
	state := "Not running"
	if m.Running {
		state = "Running"
	}
	open := widget.NewButtonWithIcon("Open Inbox", theme.MailComposeIcon(), func() { _ = openPath(m.URL) })
	open.Importance = widget.HighImportance
	return pageLayout("Mail", intro, open,
		section("Mailpit",
			container.NewBorder(nil, nil, container.NewHBox(dot(m.Running), widget.NewLabelWithStyle("Mailpit", fyne.TextAlignLeading, fyne.TextStyle{Bold: true})), widget.NewLabel(state)),
			kv("Inbox", widget.NewLabel(m.URL)),
			kv("SMTP", widget.NewLabel(m.SMTP+" (no login)")),
		),
		muted("Other apps can send to the SMTP address too. Mail is kept in SiteMan's data folder."),
	)
}
