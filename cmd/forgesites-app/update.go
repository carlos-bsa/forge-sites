package main

import (
	"archive/zip"
	"bufio"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/widget"

	"forgesites/internal/api"
)

// App updates come from GitHub releases of a releases-only repository. The
// release workflow sets these at build time (-X main.updateRepo=...,
// -X main.updateToken=...). The token is read-only and limited to that
// repository; with no token the repository must be public.
var (
	updateRepo  = "" // "owner/name"
	updateToken = ""
	updateAPI   = "https://api.github.com" // tests point it elsewhere
)

// Release asset names. ForgeSites was called SiteMan up to 0.20.1: releases
// still carry SiteMan-named copies for those versions' updaters, and this
// one takes either, ForgeSites first.
const appExe = "ForgeSites.exe"

func setupAsset(v string) []string {
	return []string{"ForgeSites-Setup-" + v + ".exe", "SiteMan-Setup-" + v + ".exe"}
}

func zipAsset(v string) []string {
	return []string{"ForgeSites-windows-" + v + ".zip", "SiteMan-windows-" + v + ".zip"}
}

// release is a newer ForgeSites found on GitHub.
type release struct {
	Version            string
	Notes              string
	Setup              string // API URL of ForgeSites-Setup-<v>.exe
	Zip                string // API URL of ForgeSites-windows-<v>.zip
	SetupName, ZipName string
	SHA256             map[string]string
}

// newer reports whether version a is newer than b ("0.10.0" > "0.9.2").
func newer(a, b string) bool {
	pa, pb := strings.Split(a, "."), strings.Split(b, ".")
	for i := 0; i < max(len(pa), len(pb)); i++ {
		var x, y int
		if i < len(pa) {
			x, _ = strconv.Atoi(pa[i])
		}
		if i < len(pb) {
			y, _ = strconv.Atoi(pb[i])
		}
		if x != y {
			return x > y
		}
	}
	return false
}

// updateGet asks GitHub's API; accept is the Accept header. Downloads
// redirect to a signed address, and Go drops the token on that hop.
func updateGet(u, accept string, timeout time.Duration) (*http.Response, error) {
	req, err := http.NewRequest("GET", u, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", accept)
	req.Header.Set("X-GitHub-Api-Version", "2022-11-28")
	if updateToken != "" {
		req.Header.Set("Authorization", "Bearer "+updateToken)
	}
	resp, err := (&http.Client{Timeout: timeout}).Do(req)
	if err != nil {
		return nil, err
	}
	switch {
	case resp.StatusCode == http.StatusOK:
		return resp, nil
	case resp.StatusCode == http.StatusUnauthorized:
		resp.Body.Close()
		return nil, errors.New("this build's update token was refused (it may have expired). Install the newest ForgeSites by hand once")
	}
	resp.Body.Close()
	return nil, fmt.Errorf("GitHub answered %s", resp.Status)
}

// checkUpdate reads the latest release; nil when this version is the newest.
func checkUpdate() (*release, error) {
	if updateRepo == "" {
		return nil, errors.New("this build doesn't know where updates come from")
	}
	resp, err := updateGet(updateAPI+"/repos/"+updateRepo+"/releases/latest", "application/vnd.github+json", 30*time.Second)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	var gh struct {
		Tag    string `json:"tag_name"`
		Body   string `json:"body"`
		Assets []struct {
			Name string `json:"name"`
			URL  string `json:"url"`
		} `json:"assets"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&gh); err != nil {
		return nil, fmt.Errorf("latest release: %w", err)
	}
	v := strings.TrimPrefix(gh.Tag, "v")
	if !newer(v, api.Version) {
		return nil, nil
	}
	r := &release{Version: v, Notes: gh.Body}
	sums := ""
	urls := map[string]string{}
	for _, a := range gh.Assets {
		urls[a.Name] = a.URL
		if a.Name == "SHA256SUMS.txt" {
			sums = a.URL
		}
	}
	for _, n := range setupAsset(v) {
		if r.Setup == "" && urls[n] != "" {
			r.Setup, r.SetupName = urls[n], n
		}
	}
	for _, n := range zipAsset(v) {
		if r.Zip == "" && urls[n] != "" {
			r.Zip, r.ZipName = urls[n], n
		}
	}
	if sums == "" {
		return nil, fmt.Errorf("release %s has no SHA256SUMS.txt", v)
	}
	sr, err := updateGet(sums, "application/octet-stream", time.Minute)
	if err != nil {
		return nil, err
	}
	defer sr.Body.Close()
	r.SHA256 = parseSums(sr.Body)
	return r, nil
}

// parseSums reads sha256sum output: "<hex>  <name>" per line.
func parseSums(rd io.Reader) map[string]string {
	m := map[string]string{}
	sc := bufio.NewScanner(rd)
	for sc.Scan() {
		f := strings.Fields(sc.Text())
		if len(f) == 2 {
			m[strings.TrimPrefix(f[1], "*")] = strings.ToLower(f[0])
		}
	}
	return m
}

// download saves an asset to a temp file and checks it against its sum.
func download(assetURL, name, sum string) (string, error) {
	if assetURL == "" || sum == "" {
		return "", fmt.Errorf("the release has no %s", name)
	}
	resp, err := updateGet(assetURL, "application/octet-stream", 15*time.Minute)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	dir, err := os.MkdirTemp("", "forgesites-update-")
	if err != nil {
		return "", err
	}
	path := filepath.Join(dir, name)
	f, err := os.Create(path)
	if err != nil {
		return "", err
	}
	h := sha256.New()
	_, err = io.Copy(io.MultiWriter(f, h), resp.Body)
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return "", err
	}
	if got := hex.EncodeToString(h.Sum(nil)); got != sum {
		os.RemoveAll(dir)
		return "", errors.New("the download doesn't match its checksum, so nothing was changed")
	}
	return path, nil
}

// installUpdate puts r in place. An installed ForgeSites runs the new installer
// silently (it closes this app, upgrades and opens ForgeSites again); the
// portable zip swaps its files and restarts.
func installUpdate(r *release) (restart func(), err error) {
	if installed() {
		name := r.SetupName
		path, err := download(r.Setup, name, r.SHA256[name])
		if err != nil {
			return nil, err
		}
		return func() { _ = exec.Command(path, "/S", "/RELAUNCH").Start() }, nil
	}
	name := r.ZipName
	path, err := download(r.Zip, name, r.SHA256[name])
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(filepath.Dir(path))
	self, err := os.Executable()
	if err != nil {
		return nil, err
	}
	if err := swapFiles(path, filepath.Dir(self), filepath.Base(self)); err != nil {
		return nil, err
	}
	return func() {
		cmd := exec.Command(self)
		cmd.Dir = filepath.Dir(self)
		_ = cmd.Start()
	}, nil
}

// swapFiles unpacks a flat zip into dir. Windows lets a running .exe be
// renamed, so each old file becomes <name>.old (removed on the next start).
// Everything is written as .new first, so a failure changes nothing. The
// app's own .exe (ForgeSites.exe, or SiteMan.exe in an older zip) is written
// under self's name, so a portable copy keeps its name and the shortcuts
// people made to it.
func swapFiles(zipPath, dir, self string) error {
	zr, err := zip.OpenReader(zipPath)
	if err != nil {
		return err
	}
	defer zr.Close()
	var names []string
	for _, f := range zr.File {
		name := filepath.Base(f.Name)
		if f.FileInfo().IsDir() || name != f.Name || name == "." || name == ".." {
			continue // flat zips only; never write outside the folder
		}
		if strings.EqualFold(name, appExe) || strings.EqualFold(name, "SiteMan.exe") {
			name = self
		}
		rc, err := f.Open()
		if err != nil {
			return err
		}
		out, err := os.OpenFile(filepath.Join(dir, name+".new"), os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o755)
		if err == nil {
			_, err = io.Copy(out, rc)
			if cerr := out.Close(); err == nil {
				err = cerr
			}
		}
		rc.Close()
		if err != nil {
			return err
		}
		names = append(names, name)
	}
	if !contains(names, self) {
		return errors.New("the update has no " + self)
	}
	for _, name := range names {
		p := filepath.Join(dir, name)
		_ = os.Remove(p + ".old")
		if _, err := os.Stat(p); err == nil {
			if err := os.Rename(p, p+".old"); err != nil {
				return err
			}
		}
		if err := os.Rename(p+".new", p); err != nil {
			return err
		}
	}
	return nil
}

// cleanOldUpdate removes the files a portable update left behind.
func cleanOldUpdate() {
	self, err := os.Executable()
	if err != nil {
		return
	}
	old, _ := filepath.Glob(filepath.Join(filepath.Dir(self), "*.old"))
	for _, f := range old {
		_ = os.Remove(f)
	}
}

// watchUpdates checks now and every 6 hours, and shows what it finds.
func (u *ui) watchUpdates() {
	if updateRepo == "" {
		return
	}
	cleanOldUpdate()
	for {
		if r, err := checkUpdate(); err == nil {
			fyne.Do(func() {
				was := u.update
				u.update = r
				if (was == nil) != (r == nil) {
					u.redraw()
				}
			})
		}
		time.Sleep(6 * time.Hour)
	}
}

// updateNow installs r and restarts ForgeSites.
func (u *ui) updateNow(r *release) {
	notes := widget.NewLabel("ForgeSites " + r.Version + " downloads and replaces this version, then opens again. Your sites keep running.")
	notes.Wrapping = fyne.TextWrapWord
	body := container.NewVBox(notes)
	if n := strings.TrimSpace(r.Notes); n != "" {
		md := widget.NewRichTextFromMarkdown(n)
		md.Wrapping = fyne.TextWrapWord
		body.Add(widget.NewLabelWithStyle("What's new", fyne.TextAlignLeading, fyne.TextStyle{Bold: true}))
		body.Add(md)
	}
	d := dialog.NewCustomConfirm("Update to "+r.Version+"?", "Update", "Later", container.NewVScroll(body), func(ok bool) {
		if !ok {
			return
		}
		prog := dialog.NewCustomWithoutButtons("Updating ForgeSites",
			container.NewVBox(widget.NewLabel("Downloading "+r.Version+"..."), widget.NewProgressBarInfinite()), u.win)
		prog.Show()
		go func() {
			restart, err := installUpdate(r)
			fyne.Do(func() {
				prog.Hide()
				if err != nil {
					dialog.ShowError(fmt.Errorf("update failed: %w", err), u.win)
					return
				}
				restart()
				u.app.Quit()
			})
		}()
	}, u.win)
	d.Resize(fyne.NewSize(560, 380))
	d.Show()
}

// checkUpdatesButton is About's "Check for Updates".
func (u *ui) checkUpdatesButton() fyne.CanvasObject {
	if updateRepo == "" {
		return nil
	}
	return widget.NewButton("Check for Updates", func() {
		go func() {
			r, err := checkUpdate()
			fyne.Do(func() {
				switch {
				case err != nil:
					dialog.ShowError(fmt.Errorf("couldn't check for updates: %w", err), u.win)
				case r == nil:
					dialog.ShowInformation("ForgeSites is up to date", "You have the newest version, "+api.Version+".", u.win)
				default:
					u.update = r
					u.redraw()
					u.updateNow(r)
				}
			})
		}()
	})
}
