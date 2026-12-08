package main

import (
	"archive/zip"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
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

	"siteman/internal/api"
)

// Where SiteMan looks for new versions. build.sh sets these from
// SITEMAN_UPDATE_URL and SITEMAN_UPDATE_TOKEN (a read-only token).
var (
	updateURL   = ""
	updateToken = ""
)

// release is latest.json, published next to each build's zip.
type release struct {
	Version string `json:"version"`
	URL     string `json:"url"` // the zip, absolute or relative to latest.json
	SHA256  string `json:"sha256"`
	Notes   string `json:"notes"`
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

func updateGet(u string) (*http.Response, error) {
	req, err := http.NewRequest("GET", u, nil)
	if err != nil {
		return nil, err
	}
	if updateToken != "" {
		req.Header.Set("Authorization", "Bearer "+updateToken)
	}
	resp, err := (&http.Client{Timeout: 10 * time.Minute}).Do(req)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode != http.StatusOK {
		resp.Body.Close()
		return nil, fmt.Errorf("%s: %s", u, resp.Status)
	}
	return resp, nil
}

// checkUpdate reads latest.json; nil when this version is the newest.
func checkUpdate() (*release, error) {
	if updateURL == "" {
		return nil, errors.New("this build has no update address")
	}
	resp, err := updateGet(updateURL)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	var r release
	if err := json.NewDecoder(resp.Body).Decode(&r); err != nil {
		return nil, fmt.Errorf("latest.json: %w", err)
	}
	if !newer(r.Version, api.Version) {
		return nil, nil
	}
	base, _ := url.Parse(updateURL)
	if ref, err := url.Parse(r.URL); err == nil && base != nil {
		r.URL = base.ResolveReference(ref).String()
	}
	return &r, nil
}

// installUpdate downloads the release, checks it, and puts its files in
// place of the running ones. Windows lets a running .exe be renamed, so
// each old file becomes <name>.old (removed on the next start).
func installUpdate(r *release) error {
	self, err := os.Executable()
	if err != nil {
		return err
	}
	dir := filepath.Dir(self)
	resp, err := updateGet(r.URL)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	tmp, err := os.CreateTemp("", "siteman-update-*.zip")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	h := sha256.New()
	if _, err := io.Copy(io.MultiWriter(tmp, h), resp.Body); err != nil {
		tmp.Close()
		return err
	}
	tmp.Close()
	if got := hex.EncodeToString(h.Sum(nil)); !strings.EqualFold(got, r.SHA256) {
		return fmt.Errorf("the download doesn't match its checksum (got %s), so nothing was changed", got[:12])
	}
	zr, err := zip.OpenReader(tmp.Name())
	if err != nil {
		return err
	}
	defer zr.Close()
	// Write everything as .new first, so a failed download changes nothing.
	var names []string
	for _, f := range zr.File {
		name := filepath.Base(f.Name)
		if f.FileInfo().IsDir() || name != f.Name || name == "." || name == ".." {
			continue // flat zips only; never write outside the folder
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
	if !contains(names, filepath.Base(self)) {
		return errors.New("the update has no " + filepath.Base(self))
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

// cleanOldUpdate removes the files an update left behind.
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
	if updateURL == "" {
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

// updateNow installs r and restarts SiteMan.
func (u *ui) updateNow(r *release) {
	msg := "SiteMan " + r.Version + " downloads, replaces this version and restarts. Your sites keep running."
	if r.Notes != "" {
		msg += "\n\nWhat's new:\n" + r.Notes
	}
	dialog.ShowConfirm("Update to "+r.Version+"?", msg, func(ok bool) {
		if !ok {
			return
		}
		bar := widget.NewProgressBarInfinite()
		prog := dialog.NewCustomWithoutButtons("Updating SiteMan", container.NewVBox(widget.NewLabel("Downloading "+r.Version+"..."), bar), u.win)
		prog.Show()
		go func() {
			err := installUpdate(r)
			fyne.Do(func() {
				prog.Hide()
				if err != nil {
					dialog.ShowError(fmt.Errorf("update failed: %w", err), u.win)
					return
				}
				if self, err := os.Executable(); err == nil {
					cmd := exec.Command(self)
					cmd.Dir = filepath.Dir(self)
					_ = cmd.Start()
				}
				u.app.Quit()
			})
		}()
	}, u.win)
}

// checkUpdatesButton is About's "Check for Updates".
func (u *ui) checkUpdatesButton() fyne.CanvasObject {
	if updateURL == "" {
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
					dialog.ShowInformation("SiteMan is up to date", "You have the newest version, "+api.Version+".", u.win)
				default:
					u.update = r
					u.updateNow(r)
				}
			})
		}()
	})
}
