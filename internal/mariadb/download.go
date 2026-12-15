package mariadb

import (
	"archive/tar"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"time"

	"forgesites/internal/paths"
)

// API is mariadb.org's release REST API. Tests point it at a fake server.
var API = "https://downloads.mariadb.org/rest-api/mariadb"

// File is one download of a release.
type File struct {
	Name     string `json:"file_name"`
	URL      string `json:"file_download_url"`
	Checksum struct {
		SHA256 string `json:"sha256sum"`
	} `json:"checksum"`
}

type releasesResp struct {
	Releases map[string]struct {
		Files []File `json:"files"`
	} `json:"releases"`
}

// Latest finds the newest patch release of version ("10.6") and its Linux
// tarball for this CPU.
func Latest(client *http.Client, version string) (string, File, error) {
	resp, err := client.Get(API + "/" + version + "/")
	if err != nil {
		return "", File{}, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", File{}, fmt.Errorf("mariadb.org: %s for version %s", resp.Status, version)
	}
	var rr releasesResp
	if err := json.NewDecoder(resp.Body).Decode(&rr); err != nil {
		return "", File{}, fmt.Errorf("mariadb.org: %w", err)
	}
	var patches []string
	for v := range rr.Releases {
		patches = append(patches, v)
	}
	sort.Slice(patches, func(i, j int) bool { return lessPatch(patches[j], patches[i]) })
	arch := map[string]string{"amd64": "x86_64", "arm64": "aarch64"}[runtime.GOARCH]
	for _, v := range patches {
		for _, f := range rr.Releases[v].Files {
			// The systemd build is the plain glibc one; the plain one also works.
			if strings.HasSuffix(f.Name, "-linux-systemd-"+arch+".tar.gz") ||
				strings.HasSuffix(f.Name, "-linux-"+arch+".tar.gz") {
				return v, f, nil
			}
		}
	}
	return "", File{}, fmt.Errorf("no Linux %s tarball for MariaDB %s on mariadb.org", arch, version)
}

func lessPatch(a, b string) bool {
	pa, pb := strings.Split(a, "."), strings.Split(b, ".")
	for i := 0; i < len(pa) && i < len(pb); i++ {
		var x, y int
		fmt.Sscan(pa[i], &x)
		fmt.Sscan(pb[i], &y)
		if x != y {
			return x < y
		}
	}
	return len(pa) < len(pb)
}

// Install downloads version's newest release into <root>/mariadb/<version>,
// checking its sha256. progress, if set, gets a line per step.
func Install(client *http.Client, root, version string, progress io.Writer) error {
	if progress == nil {
		progress = io.Discard
	}
	patch, f, err := Latest(client, version)
	if err != nil {
		return err
	}
	fmt.Fprintf(progress, "Downloading MariaDB %s (%s)\n", patch, f.Name)
	resp, err := client.Get(f.URL)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("download %s: %s", f.Name, resp.Status)
	}

	parent := filepath.Dir(paths.MariaDB(root, version))
	if err := os.MkdirAll(parent, 0o700); err != nil {
		return err
	}
	tmp, err := os.MkdirTemp(parent, ".unpack-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmp)

	// One download per version at a time (the daemon may be fetching it too).
	lock := filepath.Join(parent, ".installing-"+version)
	if st, err := os.Stat(lock); err == nil && time.Since(st.ModTime()) < 30*time.Minute {
		return fmt.Errorf("MariaDB %s is already downloading; it starts by itself when done", version)
	}
	if err := os.WriteFile(lock, nil, 0o600); err != nil {
		return err
	}
	defer os.Remove(lock)

	h := sha256.New()
	body := io.Reader(resp.Body)
	if progress != io.Discard {
		body = &progressReader{r: resp.Body, total: resp.ContentLength, w: progress, lock: lock}
	}
	if err := untar(io.TeeReader(body, h), tmp); err != nil {
		return fmt.Errorf("unpack %s: %w", f.Name, err)
	}
	// Read whatever the tar reader left so the hash covers the whole file.
	if _, err := io.Copy(h, resp.Body); err != nil {
		return err
	}
	if want := strings.ToLower(f.Checksum.SHA256); want != "" && hex.EncodeToString(h.Sum(nil)) != want {
		return fmt.Errorf("%s: checksum mismatch, not installed", f.Name)
	}

	// The tarball has one top folder, mariadb-10.6.x-linux-...
	entries, err := os.ReadDir(tmp)
	if err != nil || len(entries) != 1 || !entries[0].IsDir() {
		return fmt.Errorf("%s: unexpected layout", f.Name)
	}
	dest := paths.MariaDB(root, version)
	old := dest + ".old"
	_ = os.RemoveAll(old)
	if _, err := os.Stat(dest); err == nil {
		if err := os.Rename(dest, old); err != nil {
			return err
		}
	}
	if err := os.Rename(filepath.Join(tmp, entries[0].Name()), dest); err != nil {
		return err
	}
	_ = os.RemoveAll(old)
	if err := os.WriteFile(filepath.Join(dest, ".forgesites-release"), []byte(patch+"\n"), 0o600); err != nil {
		return err
	}
	fmt.Fprintf(progress, "MariaDB %s installed in %s\n", patch, dest)
	return nil
}

// progressReader prints how much of a download has arrived, every 5%.
type progressReader struct {
	r           io.Reader
	total, done int64
	last        int64
	w           io.Writer
	lock        string
}

func (p *progressReader) Read(b []byte) (int, error) {
	n, err := p.r.Read(b)
	p.done += int64(n)
	if p.total > 0 {
		pct := p.done * 100 / p.total
		if pct >= p.last+5 || (err == io.EOF && pct != p.last) {
			p.last = pct
			fmt.Fprintf(p.w, "  %3d%%  %d of %d MB\n", pct, p.done>>20, p.total>>20)
			_ = os.Chtimes(p.lock, time.Now(), time.Now()) // still alive
		}
	}
	return n, err
}

// skipped are tarball folders ForgeSites never uses (the test suite alone is
// most of the files).
var skipped = []string{"mysql-test/", "sql-bench/", "man/", "docs/", "include/"}

// untar unpacks a .tar.gz into dir, refusing paths that leave it.
func untar(r io.Reader, dir string) error {
	gz, err := gzip.NewReader(r)
	if err != nil {
		return err
	}
	defer gz.Close()
	tr := tar.NewReader(gz)
	for {
		hdr, err := tr.Next()
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return err
		}
		if rest, _, ok := strings.Cut(hdr.Name, "/"); ok {
			inner := strings.TrimPrefix(hdr.Name, rest+"/")
			skip := false
			for _, sk := range skipped {
				if strings.HasPrefix(inner, sk) {
					skip = true
				}
			}
			if skip {
				continue
			}
		}
		target := filepath.Join(dir, hdr.Name)
		if !strings.HasPrefix(target, filepath.Clean(dir)+string(os.PathSeparator)) {
			return fmt.Errorf("bad path %q in archive", hdr.Name)
		}
		switch hdr.Typeflag {
		case tar.TypeDir:
			if err := os.MkdirAll(target, 0o755); err != nil {
				return err
			}
		case tar.TypeReg:
			if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
				return err
			}
			out, err := os.OpenFile(target, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, os.FileMode(hdr.Mode)&0o755|0o600)
			if err != nil {
				return err
			}
			if _, err := io.Copy(out, tr); err != nil {
				out.Close()
				return err
			}
			if err := out.Close(); err != nil {
				return err
			}
		case tar.TypeSymlink:
			// Links must stay inside the release.
			link := hdr.Linkname
			if filepath.IsAbs(link) || !strings.HasPrefix(filepath.Join(filepath.Dir(target), link), filepath.Clean(dir)+string(os.PathSeparator)) {
				continue
			}
			if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
				return err
			}
			if err := os.Symlink(link, target); err != nil {
				return err
			}
		}
	}
}

// Installed lists the versions ForgeSites has downloaded.
func Installed(root string) []string {
	entries, _ := os.ReadDir(filepath.Dir(paths.MariaDB(root, "x")))
	var out []string
	for _, e := range entries {
		if e.IsDir() && !strings.HasPrefix(e.Name(), ".") && !strings.HasSuffix(e.Name(), ".old") {
			out = append(out, e.Name())
		}
	}
	return out
}

// Downloading reports whether `forgesites db install version` is running.
func Downloading(root, version string) bool {
	st, err := os.Stat(filepath.Join(filepath.Dir(paths.MariaDB(root, version)), ".installing-"+version))
	return err == nil && time.Since(st.ModTime()) < 30*time.Minute
}
