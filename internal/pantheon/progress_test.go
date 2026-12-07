package pantheon

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestGetBackupDownloads fetches the backup from the address Terminus
// prints, with progress.
func TestGetBackupDownloads(t *testing.T) {
	root, _ := setup(t)
	body := bytes.Repeat([]byte("x"), 300000)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.Write(body) }))
	defer srv.Close()
	t.Setenv("FAKE_URL", srv.URL+"/db.sql.gz")
	file := filepath.Join(t.TempDir(), "db.sql.gz")
	var out bytes.Buffer
	if err := getBackup(&out, root, "acme.live", file); err != nil {
		t.Fatalf("%v\n%s", err, out.String())
	}
	got, _ := os.ReadFile(file)
	if len(got) != len(body) || !strings.Contains(out.String(), "Downloaded done: 0.3 MB") {
		t.Fatalf("got %d bytes, output:\n%s", len(got), out.String())
	}

	// No backup at all is reported as such.
	t.Setenv("FAKE_NOBACKUP", "1")
	if err := getBackup(&out, root, "acme.live", file); err != errNoBackup {
		t.Fatalf("no backup: %v", err)
	}
}
