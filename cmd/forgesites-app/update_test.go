package main

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

func TestNewer(t *testing.T) {
	for _, c := range []struct {
		a, b string
		want bool
	}{{"0.10.0", "0.9.2", true}, {"0.6.1", "0.6.1", false}, {"0.6", "0.6.1", false}, {"1.0.0", "0.99.9", true}} {
		if newer(c.a, c.b) != c.want {
			t.Errorf("newer(%s, %s) != %v", c.a, c.b, c.want)
		}
	}
}

func TestCheckAndDownload(t *testing.T) {
	var zb bytes.Buffer
	zw := zip.NewWriter(&zb)
	w, _ := zw.Create("ForgeSites.exe")
	w.Write([]byte("new exe"))
	w, _ = zw.Create("forgesites")
	w.Write([]byte("new cli"))
	zw.Close()
	sum := sha256.Sum256(zb.Bytes())
	var srv *httptest.Server
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer tok" {
			http.Error(w, "no", 401)
			return
		}
		switch r.URL.Path {
		case "/repos/o/rel/releases/latest":
			w.Write([]byte(`{"tag_name":"v99.0.0","body":"- new","assets":[
				{"name":"ForgeSites-windows-99.0.0.zip","url":"` + srv.URL + `/a/1"},
				{"name":"ForgeSites-Setup-99.0.0.exe","url":"` + srv.URL + `/a/2"},
				{"name":"SHA256SUMS.txt","url":"` + srv.URL + `/a/3"}]}`))
		case "/a/1":
			w.Write(zb.Bytes())
		case "/a/3":
			w.Write([]byte(hex.EncodeToString(sum[:]) + "  ForgeSites-windows-99.0.0.zip\n" + "00  ForgeSites-Setup-99.0.0.exe\n"))
		}
	}))
	defer srv.Close()
	updateAPI, updateRepo, updateToken = srv.URL, "o/rel", "tok"
	defer func() { updateAPI, updateRepo, updateToken = "https://api.github.com", "", "" }()

	r, err := checkUpdate()
	if err != nil || r == nil || r.Version != "99.0.0" || r.Zip == "" || r.Setup == "" || r.Notes != "- new" || r.ZipName != "ForgeSites-windows-99.0.0.zip" {
		t.Fatalf("checkUpdate = %+v, %v", r, err)
	}
	path, err := download(r.Zip, "ForgeSites-windows-99.0.0.zip", r.SHA256["ForgeSites-windows-99.0.0.zip"])
	if err != nil {
		t.Fatal(err)
	}
	if _, err := download(r.Setup, "x.exe", r.SHA256["ForgeSites-Setup-99.0.0.exe"]); err == nil {
		t.Fatal("want checksum error")
	}
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "ForgeSites.exe"), []byte("old"), 0o755)
	if err := swapFiles(path, dir, "ForgeSites.exe"); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(filepath.Join(dir, "ForgeSites.exe")); string(b) != "new exe" {
		t.Fatalf("exe = %q", b)
	}
	if b, _ := os.ReadFile(filepath.Join(dir, "ForgeSites.exe.old")); string(b) != "old" {
		t.Fatalf("old = %q", b)
	}

	// A portable copy from before the rebrand keeps its SiteMan.exe name.
	legacy := t.TempDir()
	os.WriteFile(filepath.Join(legacy, "SiteMan.exe"), []byte("old"), 0o755)
	if err := swapFiles(path, legacy, "SiteMan.exe"); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(filepath.Join(legacy, "SiteMan.exe")); string(b) != "new exe" {
		t.Fatalf("legacy exe = %q", b)
	}
	if _, err := os.Stat(filepath.Join(legacy, "ForgeSites.exe")); err == nil {
		t.Fatal("ForgeSites.exe written next to SiteMan.exe")
	}

	updateToken = "bad"
	if _, err := checkUpdate(); err == nil {
		t.Fatal("want token error")
	}
}

func TestAssetNamesPreferForgeSites(t *testing.T) {
	if n := setupAsset("1.2.3"); n[0] != "ForgeSites-Setup-1.2.3.exe" || n[1] != "SiteMan-Setup-1.2.3.exe" {
		t.Fatal(n)
	}
	if n := zipAsset("1.2.3"); n[0] != "ForgeSites-windows-1.2.3.zip" || n[1] != "SiteMan-windows-1.2.3.zip" {
		t.Fatal(n)
	}
}
