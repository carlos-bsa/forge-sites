package main

import (
	"encoding/json"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"
)

// aiStatus is `forgesites ai status --json`.
type aiStatus struct {
	Installed bool   `json:"installed"`
	Path      string `json:"path"`
	Version   string `json:"version"`
	Connected bool   `json:"connected"`
	Error     string `json:"error"`
}

type aiState struct {
	status  *aiStatus
	loading bool
	err     string
}

func (u *ui) loadAI() {
	if u.ai.loading {
		return
	}
	u.ai.loading = true
	go func() {
		out, err := wsl("forgesites ai status --json")
		var st aiStatus
		if err == nil {
			err = json.Unmarshal([]byte(out), &st)
		}
		fyne.Do(func() {
			u.ai.loading = false
			if err != nil {
				u.ai.err = err.Error()
			} else {
				u.ai.err = ""
				u.ai.status = &st
			}
			u.redraw()
		})
	}()
}

func (u *ui) afterAI() {
	u.ai.status = nil
	u.loadAI()
}

// aiPage is Claude Code in WSL and ForgeSites' tools for it.
func (u *ui) aiPage() fyne.CanvasObject {
	intro := "Connect Claude Code to ForgeSites and it sees your sites the way ForgeSites does: URLs, folders, PHP versions, databases, logs and caught mail. It can also read logs, take snapshots, run wp-cli and pull from Pantheon for you, asking you first."
	st := u.ai.status
	if st == nil {
		if u.ai.err != "" {
			retry := widget.NewButton("Try Again", u.loadAI)
			return pageLayout("AI", intro, nil, group(row("Couldn't check Claude Code", "", retry), muted(u.ai.err)))
		}
		u.loadAI()
		return pageLayout("AI", intro, nil, group(widget.NewLabel("Checking Claude Code..."), widget.NewProgressBarInfinite()))
	}

	// Claude Code itself.
	var ccRows []fyne.CanvasObject
	if !st.Installed {
		install := widget.NewButtonWithIcon("Install Claude Code", theme.DownloadIcon(), func() {
			u.runLive("Installing Claude Code", false, "forgesites ai install", u.afterAI)
		})
		install.Importance = widget.HighImportance
		ccRows = append(ccRows, row("Claude Code isn't installed in WSL", "Anthropic's official installer, into ~/.local/bin", install))
	} else {
		update := widget.NewButtonWithIcon("Update", theme.DownloadIcon(), func() {
			u.runLive("Updating Claude Code", false, "forgesites ai update", u.afterAI)
		})
		update.Importance = widget.LowImportance
		head := container.NewVBox(widget.NewLabelWithStyle("Claude Code "+st.Version, fyne.TextAlignLeading, fyne.TextStyle{Bold: true}), note(shorten(st.Path, 60)))
		ccRows = append(ccRows, container.NewBorder(nil, nil, container.NewHBox(dot(st.Error == ""), head), update))
		if st.Error != "" {
			ccRows = append(ccRows, danger(st.Error))
		}
	}

	// ForgeSites' tools in Claude Code.
	var mcpRows []fyne.CanvasObject
	if st.Installed {
		if st.Connected {
			off := widget.NewButton("Disconnect", func() {
				dialog.ShowConfirm("Disconnect ForgeSites from Claude Code?", "Claude Code stops seeing your sites. You can connect again any time.", func(ok bool) {
					if ok {
						u.runLong("Disconnecting", func() (string, error) {
							out, err := wslRun(false, "forgesites ai disconnect")
							fyne.Do(u.afterAI)
							return out, err
						})
					}
				}, u.win)
			})
			off.Importance = widget.LowImportance
			mcpRows = append(mcpRows, container.NewBorder(nil, nil,
				container.NewHBox(dot(true), widget.NewLabelWithStyle("Connected to Claude Code", fyne.TextAlignLeading, fyne.TextStyle{Bold: true})), off),
				muted("For every project. Restart a running claude session to pick it up."))
		} else {
			on := widget.NewButton("Connect", func() {
				u.runLong("Connecting ForgeSites to Claude Code", func() (string, error) {
					out, err := wslRun(false, "forgesites ai connect")
					fyne.Do(u.afterAI)
					return out, err
				})
			})
			on.Importance = widget.HighImportance
			mcpRows = append(mcpRows, row("Not connected", "Adds ForgeSites as an MCP server for all your projects", on))
		}
	} else {
		mcpRows = append(mcpRows, muted("Install Claude Code first."))
	}

	// Claude Desktop on Windows.
	var deskRows []fyne.CanvasObject
	found, connected := desktopState()
	switch {
	case !found:
		deskRows = append(deskRows, row("Claude Desktop isn't installed", "Install it from claude.ai/download, then come back here"))
	case connected:
		off := widget.NewButton("Disconnect", func() {
			if err := setDesktop(false); err != nil {
				dialog.ShowError(err, u.win)
			}
			u.redraw()
		})
		off.Importance = widget.LowImportance
		deskRows = append(deskRows, container.NewBorder(nil, nil,
			container.NewHBox(dot(true), widget.NewLabelWithStyle("Connected to Claude Desktop", fyne.TextAlignLeading, fyne.TextStyle{Bold: true})), off),
			muted("Quit Claude Desktop fully (from the tray icon) and open it again to pick it up. ForgeSites' tools show under the tools button in a chat."))
	default:
		on := widget.NewButton("Connect", func() {
			if err := setDesktop(true); err != nil {
				dialog.ShowError(err, u.win)
			} else {
				dialog.ShowInformation("Connected", "Quit Claude Desktop fully (right-click its tray icon, Quit) and open it again. Then ask it about your sites.", u.win)
			}
			u.redraw()
		})
		on.Importance = widget.HighImportance
		deskRows = append(deskRows, row("Not connected", "Claude Desktop runs ForgeSites' tools in WSL", on))
	}

	can := muted("• List your sites with their URLs, folders, PHP and Node versions, and database logins\n" +
		"• Read a site's PHP error and request logs, and switch WordPress debug mode\n" +
		"• Read the emails your sites sent (Mailpit)\n" +
		"• Take and restore database snapshots\n" +
		"• Run wp-cli with the site's PHP, and Terminus\n" +
		"• Pull a site's database and files from Pantheon (never push)\n" +
		"• Switch a site's PHP version")
	try := muted("\"acme.test shows a white screen, find out why\"\n" +
		"\"Did the contact form on acme send its email? Show me what it said\"\n" +
		"\"Take a snapshot of acme, then update all its plugins with wp-cli\"\n" +
		"\"Pull the database from live for acme\"")

	refresh := widget.NewButtonWithIcon("", theme.ViewRefreshIcon(), u.afterAI)
	refresh.Importance = widget.LowImportance
	return pageLayout("AI", intro, refresh,
		section("Claude Code", ccRows...),
		section("ForgeSites in Claude Code (WSL)", mcpRows...),
		section("ForgeSites in Claude Desktop (Windows)", deskRows...),
		section("What Claude can do with ForgeSites", can),
		section("Try asking", try),
	)
}
