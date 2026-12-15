package main

import (
	"encoding/json"
	"errors"
	"strings"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"
)

// nodeStatus is `forgesites node status --json`.
type nodeStatus struct {
	NVM       bool     `json:"nvm"`
	NVMDir    string   `json:"nvm_dir"`
	Version   string   `json:"version"`
	Installed []string `json:"installed"`
	Default   string   `json:"default"`
	DefaultAs string   `json:"default_alias"`
	Error     string   `json:"error"`
}

type nodeState struct {
	status  *nodeStatus
	loading bool
	err     string
}

func (u *ui) loadNode() {
	if u.node.loading {
		return
	}
	u.node.loading = true
	go func() {
		out, err := wsl("forgesites node status --json")
		var st nodeStatus
		if err == nil {
			err = json.Unmarshal([]byte(out), &st)
		}
		fyne.Do(func() {
			u.node.loading = false
			if err != nil {
				u.node.err = err.Error()
			} else {
				u.node.err = ""
				u.node.status = &st
			}
			u.redraw()
		})
	}()
}

func (u *ui) afterNode() {
	u.node.status = nil
	u.loadNode()
}

// nodePage is Node through nvm: the installed versions, the default, and
// installing or removing versions.
func (u *ui) nodePage() fyne.CanvasObject {
	intro := "Node comes from nvm, like in your terminal. Projects with an .nvmrc get their version with `nvm use` in their folder; everything else uses the default."
	st := u.node.status
	if st == nil {
		if u.node.err != "" {
			retry := widget.NewButton("Try Again", u.loadNode)
			return pageLayout("Node", intro, nil, group(row("Couldn't check nvm", "", retry), muted(u.node.err)))
		}
		u.loadNode()
		return pageLayout("Node", intro, nil, group(widget.NewLabel("Checking nvm..."), widget.NewProgressBarInfinite()))
	}
	if !st.NVM {
		install := widget.NewButtonWithIcon("Install nvm", theme.DownloadIcon(), func() {
			u.runLive("Installing nvm", false, "forgesites node install-nvm", u.afterNode)
		})
		install.Importance = widget.HighImportance
		return pageLayout("Node", intro, nil, group(
			row("nvm isn't installed", "Looked in "+st.NVMDir, install),
			muted("ForgeSites runs nvm's official install script, which also adds nvm to your ~/.bashrc so terminals have it."),
		))
	}

	add := widget.NewButtonWithIcon("Install Version...", theme.ContentAddIcon(), u.installNodeDialog)
	add.Importance = widget.HighImportance

	var rows []fyne.CanvasObject
	if len(st.Installed) == 0 {
		rows = append(rows, muted("No Node versions yet. Press Install Version; the first one becomes the default."))
	}
	for _, v := range st.Installed {
		v := v
		var right []fyne.CanvasObject
		if v == st.Default {
			right = append(right, badge("Default", colAccent))
		} else {
			def := widget.NewButton("Make Default", func() {
				u.runLong("Making "+v+" the default", func() (string, error) {
					out, err := wslRun(false, "forgesites node default "+shq(v))
					fyne.Do(u.afterNode)
					return out, err
				})
			})
			def.Importance = widget.LowImportance
			del := widget.NewButtonWithIcon("", theme.DeleteIcon(), func() {
				dialog.ShowConfirm("Uninstall Node "+v+"?", "nvm removes it, with the global npm packages installed for it.", func(ok bool) {
					if ok {
						u.runLong("Uninstalling Node "+v, func() (string, error) {
							out, err := wslRun(false, "forgesites node uninstall "+shq(v))
							fyne.Do(u.afterNode)
							return out, err
						})
					}
				}, u.win)
			})
			del.Importance = widget.LowImportance
			right = append(right, def, del)
		}
		rows = append(rows, container.NewBorder(nil, nil,
			container.NewHBox(dot(v == st.Default), widget.NewLabelWithStyle("Node "+strings.TrimPrefix(v, "v"), fyne.TextAlignLeading, fyne.TextStyle{Bold: true})),
			container.NewHBox(right...)))
	}

	info := "nvm " + st.Version + " in " + st.NVMDir
	if st.DefaultAs != "" && st.DefaultAs != st.Default {
		info += ". The default alias is \"" + st.DefaultAs + "\""
	}
	body := []fyne.CanvasObject{section("Installed versions", rows...), muted(info)}
	if st.Error != "" {
		body = append(body, danger(st.Error))
	}
	if sites := u.nodeSites(); len(sites) > 0 {
		body = append(body, section("Sites that ask for a version", sites...))
	}
	refresh := widget.NewButtonWithIcon("", theme.ViewRefreshIcon(), u.afterNode)
	refresh.Importance = widget.LowImportance
	return pageLayout("Node", intro, container.NewHBox(refresh, add), body...)
}

// nodeSites lists sites pinning a Node version (.nvmrc, .node-version,
// package.json engines) and whether it is installed.
func (u *ui) nodeSites() []fyne.CanvasObject {
	var rows []fyne.CanvasObject
	for _, s := range u.sites {
		if s.Node.Version == "" || s.Node.Source == "default" {
			continue
		}
		ok := false
		for _, v := range u.node.status.Installed {
			if v == "v"+strings.TrimPrefix(s.Node.Version, "v") || strings.HasPrefix(v, "v"+strings.TrimPrefix(s.Node.Version, "v")+".") {
				ok = true
			}
		}
		detail := "Node " + s.Node.Version + " from " + s.Node.Source
		var right []fyne.CanvasObject
		if !ok {
			want := s.Node.Version
			inst := widget.NewButton("Install "+want, func() {
				u.runLive("Installing Node "+want, false, "forgesites node install "+shq(want), u.afterNode)
			})
			right = append(right, inst)
			detail += ", not installed"
		}
		rows = append(rows, container.NewBorder(nil, nil, container.NewHBox(dot(ok), widget.NewLabel(s.Name), note(detail)), container.NewHBox(right...)))
	}
	return rows
}

// installNodeDialog offers the newest release of each LTS line, or any
// version typed in.
func (u *ui) installNodeDialog() {
	pick := widget.NewSelectEntry(nil)
	pick.SetPlaceHolder("Loading the versions nvm offers...")
	all := widget.NewCheck("Show every release line, not only LTS", nil)
	load := func() {
		cmd := "forgesites node available --json"
		if all.Checked {
			cmd = "forgesites node available --all --json"
		}
		go func() {
			out, err := wslRun(false, cmd)
			var list []string
			if err == nil {
				err = json.Unmarshal([]byte(out), &list)
			} else {
				err = errors.New(strings.TrimSpace(out))
			}
			fyne.Do(func() {
				if err != nil {
					pick.SetPlaceHolder("Couldn't list versions; type one (e.g. 22)")
					return
				}
				pick.SetOptions(list)
				pick.SetPlaceHolder("Choose or type a version (22, lts/iron, v20.11.1)")
				if pick.Text == "" && len(list) > 0 {
					pick.SetText(list[0])
				}
			})
		}()
	}
	all.OnChanged = func(bool) { load() }
	load()
	d := dialog.NewCustomConfirm("Install a Node version", "Install", "Cancel",
		container.NewVBox(pick, all, muted("nvm downloads the official build. The first version you install becomes the default.")),
		func(ok bool) {
			v := strings.TrimSpace(pick.Text)
			if !ok || v == "" {
				return
			}
			u.runLive("Installing Node "+v, false, "forgesites node install "+shq(v), u.afterNode)
		}, u.win)
	d.Resize(fyne.NewSize(520, 240))
	d.Show()
}
