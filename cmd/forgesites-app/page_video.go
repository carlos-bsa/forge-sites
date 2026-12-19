package main

// Tools > Video compression (0.23.0): pick a video, choose a format and how
// hard to squeeze it, press Compress. ffmpeg runs in WSL
// (`forgesites video compress`); the app installs it with apt on the user's
// click and shows the progress with a Cancel button.

import (
	"encoding/json"
	"fmt"
	"path/filepath"
	"runtime"
	"strings"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/storage"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	"forgesites/internal/video"
)

type videoState struct {
	status  *video.Status
	loading bool
	err     string
	// The form, kept while the page redraws.
	file, format, quality string
	width                 int
	noAudio               bool
	// The last result: the new file (a Windows path) and its sizes.
	lastOut, lastSaved string
}

func (u *ui) loadVideo() {
	if u.video.loading {
		return
	}
	u.video.loading = true
	go func() {
		out, err := wsl("forgesites video status --json")
		var st video.Status
		if err == nil {
			err = json.Unmarshal([]byte(out), &st)
		}
		fyne.Do(func() {
			u.video.loading = false
			if err != nil {
				u.video.err = err.Error()
			} else {
				u.video.err = ""
				u.video.status = &st
			}
			u.redraw()
		})
	}()
}

// toolsPlace is Tools: a list of tools (only video compression so far) and
// the picked one beside it.
func (u *ui) toolsPlace(current string) fyne.CanvasObject {
	vid := item2{"Video compression", "ffmpeg · checking", cardOff}
	if st := u.video.status; st != nil {
		if st.Installed {
			vid.detail, vid.state = "ffmpeg "+shortVersion(st.Version), cardOK
		} else {
			vid.detail = "ffmpeg not installed yet"
		}
	}
	rows := []fyne.CanvasObject{
		listItem(vid.state, vid.name, vid.detail, current == "Video", func() { u.goTo("Video") }),
	}
	return listAndDetail("Tools", nil, rows, detailPane(u.pages[u.current].build()))
}

// shortVersion is "6.1.1" from "6.1.1-3ubuntu5".
func shortVersion(v string) string {
	v, _, _ = strings.Cut(v, "-")
	return v
}

// videoPage is the video compression tool.
func (u *ui) videoPage() fyne.CanvasObject {
	const title = "Video compression"
	intro := "Make a smaller copy of a video for a website. The original stays as it is; the copy is saved next to it."
	st := u.video.status
	if st == nil {
		if u.video.err != "" {
			retry := widget.NewButton("Try Again", u.loadVideo)
			return pageLayout(title, intro, nil, group(row("Couldn't check ffmpeg", "", retry), muted(u.video.err)))
		}
		u.loadVideo()
		return pageLayout(title, intro, nil, group(widget.NewLabel("Checking ffmpeg..."), widget.NewProgressBarInfinite()))
	}
	if !st.Installed {
		install := widget.NewButtonWithIcon("Install ffmpeg", theme.DownloadIcon(), func() {
			u.runLive("Installing ffmpeg", true, "forgesites video install", func() {
				u.video.status = nil
				u.loadVideo()
			})
		})
		install.Importance = widget.HighImportance
		return pageLayout(title, intro, nil, group(
			row("ffmpeg isn't installed", "ForgeSites compresses videos with ffmpeg in WSL.", install),
			muted("ForgeSites installs Ubuntu's ffmpeg package with apt. It takes a minute or two."),
		))
	}

	v := &u.video
	if v.format == "" {
		v.format, v.quality = video.Formats[0].Key, "balanced"
	}

	// The video
	file := widget.NewEntry()
	file.SetPlaceHolder(`C:\Users\you\Videos\hero.mp4 or /var/www/websites/site/video.mp4`)
	file.SetText(v.file)
	file.OnChanged = func(s string) { v.file = s }
	browse := widget.NewButtonWithIcon("Choose Video...", theme.FolderOpenIcon(), func() {
		d := dialog.NewFileOpen(func(r fyne.URIReadCloser, err error) {
			if err != nil || r == nil {
				return
			}
			r.Close()
			p := r.URI().Path()
			if runtime.GOOS == "windows" {
				p = filepath.FromSlash(strings.TrimPrefix(p, "/")) // "/C:/x" on some drivers
			}
			v.file = p
			file.SetText(p)
		}, u.win)
		d.SetFilter(storage.NewExtensionFileFilter(append(video.Exts, upper(video.Exts)...)))
		d.Resize(fyne.NewSize(820, 560))
		d.Show()
	})
	browse.Importance = widget.HighImportance

	// Format
	var formatNames []string
	for _, f := range video.Formats {
		formatNames = append(formatNames, f.Name)
	}
	formatDetail := muted("")
	format := widget.NewRadioGroup(formatNames, func(name string) {
		for _, f := range video.Formats {
			if f.Name == name {
				v.format = f.Key
				formatDetail.SetText(f.Detail)
			}
		}
	})
	format.Horizontal = true
	format.Required = true // a second tap must not clear the choice
	for _, f := range video.Formats {
		if f.Key == v.format {
			format.SetSelected(f.Name)
		}
	}

	// Quality
	var qualityNames []string
	for _, q := range video.Qualities {
		qualityNames = append(qualityNames, q.Name)
	}
	quality := widget.NewRadioGroup(qualityNames, func(name string) {
		for _, q := range video.Qualities {
			if q.Name == name {
				v.quality = q.Key
			}
		}
	})
	quality.Horizontal = true
	quality.Required = true
	for _, q := range video.Qualities {
		if q.Key == v.quality {
			quality.SetSelected(q.Name)
		}
	}

	// Size
	widthName := func(w int) string {
		if w == 0 {
			return "Original size"
		}
		return fmt.Sprintf("Up to %d px wide", w)
	}
	var widthNames []string
	for _, w := range video.Widths {
		widthNames = append(widthNames, widthName(w))
	}
	width := widget.NewSelect(widthNames, func(name string) {
		for _, w := range video.Widths {
			if widthName(w) == name {
				v.width = w
			}
		}
	})
	width.SetSelected(widthName(v.width))

	audio := widget.NewCheck("Remove the sound (background and hero videos)", func(b bool) { v.noAudio = b })
	audio.SetChecked(v.noAudio)

	compress := widget.NewButtonWithIcon("Compress", theme.MediaPlayIcon(), func() { u.compressVideo() })
	compress.Importance = widget.HighImportance

	body := []fyne.CanvasObject{
		section("Video", container.NewBorder(nil, nil, nil, browse, file),
			muted("MP4, WebM, MOV, MKV and most other videos. A path on Windows or in WSL.")),
		section("Options",
			row("Format", "", format), formatDetail,
			row("Quality", "Balanced is what the team uses for most videos. Smallest file can look softer.", quality),
			row("Size", "Never made larger than the original.", container.NewGridWrap(fyne.NewSize(200, width.MinSize().Height), width)),
			audio,
		),
		container.NewHBox(compress),
	}
	if v.lastOut != "" {
		openFile := widget.NewButtonWithIcon("Play", theme.MediaPlayIcon(), func() { _ = openPath(v.lastOut) })
		openFile.Importance = widget.LowImportance
		folder := widget.NewButtonWithIcon("Show Folder", theme.FolderOpenIcon(), func() { _ = openPath(filepath.Dir(v.lastOut)) })
		folder.Importance = widget.LowImportance
		body = append(body, section("Last video", row(filepath.Base(v.lastOut), v.lastSaved, openFile, folder)))
	}
	body = append(body, muted("Uses ffmpeg "+st.Version+" in WSL. Videos on Windows drives work; ones inside WSL compress faster."))
	return pageLayout(title, intro, nil, body...)
}

func upper(exts []string) []string {
	out := make([]string, len(exts))
	for i, e := range exts {
		out[i] = strings.ToUpper(e)
	}
	return out
}

// compressVideo runs `forgesites video compress` with the form's choices in
// a dialog with a progress bar and Cancel.
func (u *ui) compressVideo() {
	v := &u.video
	in := strings.TrimSpace(strings.Trim(strings.TrimSpace(v.file), `"`))
	if in == "" {
		dialog.ShowInformation("Choose a video", "Press Choose Video... and pick the video to compress.", u.win)
		return
	}
	go func() {
		lin, err := toLinuxPath(in)
		if err != nil || lin == "" {
			fyne.Do(func() { dialog.ShowError(fmt.Errorf("couldn't find %s in WSL: %v", in, err), u.win) })
			return
		}
		args := []string{"forgesites", "video", "compress", lin, "--format", v.format, "--quality", v.quality}
		if v.width > 0 {
			args = append(args, "--width", fmt.Sprint(v.width))
		}
		if v.noAudio {
			args = append(args, "--no-audio")
		}
		quoted := make([]string, len(args))
		for i, a := range args {
			quoted[i] = shq(a)
		}
		fyne.Do(func() { u.videoDialog(filepath.Base(in), strings.Join(quoted, " ")) })
	}()
}

func (u *ui) videoDialog(name, script string) {
	status := widget.NewLabel("Starting...")
	bar := widget.NewProgressBar()
	out := widget.NewMultiLineEntry()
	out.TextStyle = fyne.TextStyle{Monospace: true}
	out.Wrapping = fyne.TextWrapBreak
	out.SetMinRowsVisible(6)
	var d *dialog.CustomDialog
	done := false
	cancel := widget.NewButton("Cancel", nil)
	cancel.OnTapped = func() {
		if done {
			d.Hide()
			return
		}
		cancel.Disable()
		status.SetText("Cancelling...")
		go func() { _, _ = wsl("forgesites video cancel") }()
	}
	d = dialog.NewCustomWithoutButtons("Compressing "+name, container.NewBorder(container.NewVBox(status, bar), container.NewHBox(cancel), nil, nil, out), u.win)
	d.Resize(fyne.NewSize(720, 380))
	d.Show()

	var lines []string
	var saved, linOut string
	go func() {
		err := wslStream(false, script, func(l string, replace bool) {
			fyne.Do(func() {
				if p, ok := video.ParseProgress(l); ok {
					bar.SetValue(float64(p) / 100)
					status.SetText(strings.TrimSpace(l))
				}
				if s, ok := strings.CutPrefix(l, "Saving as "); ok {
					linOut = s
				}
				if s, ok := strings.CutPrefix(l, "Done: "); ok {
					saved = s
				}
				if replace && len(lines) > 0 {
					lines[len(lines)-1] = l
				} else {
					lines = append(lines, l)
				}
				out.SetText(strings.Join(lines, "\n"))
				out.CursorRow = len(lines)
				out.Refresh()
			})
		})
		winOut := ""
		if err == nil && linOut != "" {
			winOut = linOut
			if runtime.GOOS == "windows" {
				if w, werr := wsl("wslpath -w " + shq(linOut)); werr == nil && strings.TrimSpace(w) != "" {
					winOut = strings.TrimSpace(w)
				} else {
					winOut = toWindowsPath(linOut)
				}
			}
		}
		fyne.Do(func() {
			done = true
			cancel.Enable()
			cancel.SetText("Close")
			if err != nil {
				msg := "✗ Failed"
				if len(lines) > 0 && strings.Contains(lines[len(lines)-1], "cancelled") {
					msg = "Cancelled. Nothing was saved."
				}
				status.SetText(msg)
				status.Importance = widget.DangerImportance
				status.Refresh()
				return
			}
			bar.SetValue(1)
			status.SetText("✓ Done: " + saved)
			status.Importance = widget.SuccessImportance
			status.Refresh()
			u.video.lastOut, u.video.lastSaved = winOut, saved
			u.app.SendNotification(fyne.NewNotification("ForgeSites", name+" compressed: "+saved))
			u.redraw()
		})
	}()
}
