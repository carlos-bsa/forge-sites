package web

import (
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestMediaOrigin(t *testing.T) {
	for in, want := range map[string]string{
		"example.com":                      "https://example.com",
		"https://WWW.Example.com/path?x=1": "https://www.example.com",
		"http://live-acme.pantheonsite.io": "http://live-acme.pantheonsite.io",
		"acmeprod.wpengine.com:8443":       "https://acmeprod.wpengine.com:8443",
	} {
		if got, err := MediaOrigin(in); err != nil || got != want {
			t.Errorf("%q: %q %v, want %q", in, got, err, want)
		}
	}
	for _, bad := range []string{"", "ftp://x.com", "https://a b.com", "https://x.com{y}", "https://u:p@x.com", "-x.com"} {
		if got, err := MediaOrigin(bad); err == nil {
			t.Errorf("%q accepted as %q", bad, got)
		}
	}
}

// TestMediaFromServes runs Caddy: a missing upload comes from the live
// origin, a local one from disk, and PHP under uploads is never fetched.
func TestMediaFromServes(t *testing.T) {
	var gotHost, gotCookie string
	live := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotHost, gotCookie = r.Host, r.Header.Get("Cookie")
		http.SetCookie(w, &http.Cookie{Name: "live", Value: "1"})
		io.WriteString(w, "live "+r.URL.Path)
	}))
	defer live.Close()
	dir := t.TempDir()
	root := filepath.Join(dir, "www")
	os.MkdirAll(filepath.Join(root, "wp-content/uploads/2024"), 0o755)
	os.WriteFile(filepath.Join(root, "wp-content/uploads/2024/here.jpg"), []byte("local"), 0o644)
	origin, err := MediaOrigin(live.URL)
	if err != nil {
		t.Fatal(err)
	}
	srv := &Server{}
	cf := Caddyfile(Options{HTTPPort: 18491, HTTPSPort: 18492, TLD: "test", Storage: filepath.Join(dir, "caddy")},
		[]Site{{Name: "m", Domains: []string{"m.test"}, Root: root, WordPress: true, MediaFrom: origin}})
	if err := srv.Apply(cf); err != nil {
		t.Fatalf("%v\n%s", err, cf)
	}
	defer srv.Stop()
	get := func(path string) (int, string, *http.Response) {
		req, _ := http.NewRequest("GET", "http://127.0.0.1:18491"+path, nil)
		req.Host = "m.test"
		req.Header.Set("Cookie", "wordpress_logged_in=secret")
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		b, _ := io.ReadAll(resp.Body)
		return resp.StatusCode, string(b), resp
	}
	if code, body, _ := get("/wp-content/uploads/2024/here.jpg"); code != 200 || body != "local" {
		t.Errorf("local file: %d %q", code, body)
	}
	code, body, resp := get("/wp-content/uploads/2024/gone.jpg")
	if code != 200 || body != "live /wp-content/uploads/2024/gone.jpg" {
		t.Errorf("missing file: %d %q", code, body)
	}
	if want := strings.TrimPrefix(live.URL, "http://"); gotHost != want {
		t.Errorf("Host sent to live = %q, want %q", gotHost, want)
	}
	if gotCookie != "" {
		t.Errorf("cookie passed to live: %q", gotCookie)
	}
	if len(resp.Cookies()) != 0 {
		t.Errorf("live's cookie passed back: %v", resp.Cookies())
	}
	gotHost = ""
	if code, _, _ := get("/wp-content/uploads/evil.php"); code != 403 || gotHost != "" {
		t.Errorf("php under uploads: %d, live asked: %v", code, gotHost != "")
	}
	if code, _, _ := get("/wp-content/themes/x.css"); code != 404 || gotHost != "" {
		t.Errorf("non-upload: %d, live asked: %v", code, gotHost != "")
	}
}
