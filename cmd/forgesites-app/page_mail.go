package main

import (
	"fmt"
	"net"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	"forgesites/internal/api"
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
			u.runLive("Installing Mailpit", false, "forgesites mail install")
		})
		install.Importance = widget.HighImportance
		return pageLayout("Mail", intro, nil,
			group(row("Mailpit isn't installed", "", install),
				muted("About 15 MB from Mailpit's GitHub releases. Until it's installed, email from your sites fails instead of being sent.")))
	}
	state := "Not running"
	switch {
	case !u.st.Parts.Mail:
		state = "Off · mail is kept for when you turn it on"
	case m.Running:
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
	var open fyne.CanvasObject
	if u.st.Parts.Mail {
		b := widget.NewButtonWithIcon("Open Inbox", theme.MailComposeIcon(), func() { _ = openPath(inbox) })
		b.Importance = widget.HighImportance
		open = b
	} else {
		open = nil // the switch on the Mailpit row turns it on
	}
	body := u.webBanner()
	body = append(body, section("Mailpit",
		container.NewBorder(nil, nil, container.NewHBox(dot(m.Running), widget.NewLabelWithStyle("Mailpit", fyne.TextAlignLeading, fyne.TextStyle{Bold: true})), container.NewHBox(widget.NewLabel(state), u.partButton("mail", u.st.Parts.Mail))),
		kv("Inbox", widget.NewLabel(m.URL)),
		kv("SMTP", widget.NewLabel(m.SMTP+" (no login)")),
	))
	body = append(body, u.smtpSettings(m))
	body = append(body, problem...)
	body = append(body, muted("Other apps can send to the SMTP address too. Mail is kept in ForgeSites' data folder."))
	return pageLayout("Mail", intro, open, body...)
}

// smtpSettings lists what to type into an app's SMTP settings (WP Mail SMTP,
// a Laravel .env, a mail client) to send to Mailpit.
func (u *ui) smtpSettings(m api.Mail) fyne.CanvasObject {
	host, port, err := net.SplitHostPort(m.SMTP)
	if err != nil {
		host, port = "127.0.0.1", "1025"
	}
	copyRow := func(label, value string) fyne.CanvasObject {
		cp := widget.NewButtonWithIcon("", theme.ContentCopyIcon(), func() { u.app.Clipboard().SetContent(value) })
		cp.Importance = widget.LowImportance
		v := widget.NewLabelWithStyle(value, fyne.TextAlignTrailing, fyne.TextStyle{Monospace: true})
		return container.NewBorder(nil, nil, widget.NewLabel(label), cp, v)
	}
	return section("SMTP settings",
		copyRow("Host", host),
		copyRow("Port", port),
		kv("Encryption", widget.NewLabel("None")),
		kv("Authentication", widget.NewLabel("None (any username and password work)")),
		muted("From your sites in WSL use "+host+". From Windows apps use localhost:"+port+". ForgeSites' WordPress sites are already set up through WP Mail SMTP's WPMS_* constants, so they need nothing."),
	)
}
