package main

import (
	"os"
	"path/filepath"
	"runtime/debug"
	"strings"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/widget"
)

// The Windows app has no console, so a crash would vanish without a trace.
// Go writes the crash to crash.log instead, and the next start shows it.

func crashFile() string {
	dir, err := os.UserCacheDir()
	if err != nil {
		return ""
	}
	return filepath.Join(dir, "SiteMan", "crash.log")
}

// keepCrashes sends a crash's report to crash.log, and returns the report of
// the last crash, if there was one since the app last showed it.
func keepCrashes() string {
	f := crashFile()
	if f == "" {
		return ""
	}
	_ = os.MkdirAll(filepath.Dir(f), 0o755)
	last := ""
	if data, err := os.ReadFile(f); err == nil && len(strings.TrimSpace(string(data))) > 0 {
		last = string(data)
		_ = os.Rename(f, filepath.Join(filepath.Dir(f), "crash-"+time.Now().Format("20060102-150405")+".log"))
	}
	if out, err := os.Create(f); err == nil {
		_ = debug.SetCrashOutput(out, debug.CrashOptions{})
		out.Close() // SetCrashOutput keeps its own copy
	}
	return last
}

// showCrash tells you the app closed unexpectedly, with the report to copy.
func (u *ui) showCrash(report string) {
	if len(report) > 6000 {
		report = report[:6000]
	}
	t := widget.NewLabelWithStyle(report, fyne.TextAlignLeading, fyne.TextStyle{Monospace: true})
	t.Wrapping = fyne.TextWrapWord
	scroll := container.NewVScroll(t)
	scroll.SetMinSize(fyne.NewSize(640, 280))
	cp := widget.NewButton("Copy Report", func() { u.app.Clipboard().SetContent(report) })
	dialog.ShowCustom("ForgeSites closed unexpectedly last time", "Close",
		container.NewBorder(widget.NewLabel("Sorry about that. Copy this report and paste it in the chat so it can be fixed."), container.NewHBox(cp), nil, nil, scroll), u.win)
}
