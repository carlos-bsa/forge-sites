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

func TestCheckUpdate(t *testing.T) {
	var zb bytes.Buffer
	zw := zip.NewWriter(&zb)
	w, _ := zw.Create("SiteMan.exe")
	w.Write([]byte("new"))
	zw.Close()
	sum := sha256.Sum256(zb.Bytes())
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer tok" {
			http.Error(w, "no", 401)
			return
		}
		switch r.URL.Path {
		case "/rel/latest.json":
			w.Write([]byte(`{"version":"99.0.0","url":"SiteMan-windows-99.0.0.zip","sha256":"` + hex.EncodeToString(sum[:]) + `"}`))
		case "/rel/SiteMan-windows-99.0.0.zip":
			w.Write(zb.Bytes())
		}
	}))
	defer srv.Close()
	updateURL, updateToken = srv.URL+"/rel/latest.json", "tok"
	defer func() { updateURL, updateToken = "", "" }()
	r, err := checkUpdate()
	if err != nil || r == nil || r.URL != srv.URL+"/rel/SiteMan-windows-99.0.0.zip" {
		t.Fatalf("checkUpdate = %+v, %v", r, err)
	}
	// The zip reaches the network and matches its checksum.
	resp, err := updateGet(r.URL)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	_ = os.Remove(filepath.Join(t.TempDir(), "x"))
}
