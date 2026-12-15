package main

import (
	"os"
	"path/filepath"
)

// ForgeSites was called SiteMan up to 0.21.0. The app moves what it kept on
// Windows under that name when it opens; WSL is moved by setup (see
// internal/setup fromSiteMan), the .test helper by its own install.

const (
	appID    = "agency.blacksmith.forgesites"
	oldAppID = "agency.blacksmith.siteman"
)

// appDataDir is the app's own folder: crash.log, last.json, slow-start.txt.
func appDataDir() string {
	dir, err := os.UserCacheDir()
	if err != nil {
		return ""
	}
	return filepath.Join(dir, "ForgeSites")
}

// moveFromSiteMan renames %LOCALAPPDATA%\SiteMan and Fyne's preferences
// folder (recent sites, editor, keep running) to their new names, where only
// the old one exists. It runs before anything reads them.
func moveFromSiteMan() {
	if dir, err := os.UserCacheDir(); err == nil {
		moveIfOnlyOld(filepath.Join(dir, "SiteMan"), filepath.Join(dir, "ForgeSites"))
	}
	var roots []string
	if home, err := os.UserHomeDir(); err == nil {
		roots = append(roots, filepath.Join(home, "AppData", "Roaming", "fyne")) // Windows
	}
	if dir, err := os.UserConfigDir(); err == nil {
		roots = append(roots, filepath.Join(dir, "fyne")) // Linux
	}
	for _, r := range roots {
		moveIfOnlyOld(filepath.Join(r, oldAppID), filepath.Join(r, appID))
	}
}

func moveIfOnlyOld(old, new string) {
	if _, err := os.Stat(new); err == nil {
		return
	}
	if fi, err := os.Stat(old); err != nil || !fi.IsDir() {
		return
	}
	_ = os.Rename(old, new)
}
