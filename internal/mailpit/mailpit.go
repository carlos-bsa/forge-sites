// Package mailpit runs Mailpit, which catches every email the sites send.
// PHP's mail() goes to it through `forgesites sendmail`, WordPress's WP Mail
// SMTP through the constants in wp-config-local.php, and you read the mail
// at mailpit.<tld>. Mailpit is one static binary from its GitHub releases,
// kept in <root>/mailpit.
package mailpit

import (
	"archive/tar"
	"compress/gzip"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"time"

	"forgesites/internal/paths"
	"forgesites/internal/supervisor"
)

// Release is where the latest build comes from. Tests point it elsewhere.
var Release = "https://github.com/axllent/mailpit/releases/latest/download"

// Dir is where ForgeSites keeps the binary and the mail database.
func Dir(root string) string { return filepath.Join(root, "mailpit") }

// Find returns the Mailpit binary: ForgeSites' copy, else one on PATH.
func Find(root string) (string, error) {
	p := filepath.Join(Dir(root), "mailpit")
	if st, err := os.Stat(p); err == nil && !st.IsDir() {
		return p, nil
	}
	if p, err := exec.LookPath("mailpit"); err == nil {
		return p, nil
	}
	return "", errors.New("Mailpit is not installed; run `forgesites mail install`")
}

// SpecName is Mailpit's supervisor name.
const SpecName = "mailpit"

// Spec runs Mailpit on 127.0.0.1: SMTP on smtpPort, the web UI on uiPort.
func Spec(root, bin string, smtpPort, uiPort int) supervisor.Spec {
	return supervisor.Spec{
		Name: SpecName,
		Path: bin,
		Args: []string{
			"--smtp", fmt.Sprintf("127.0.0.1:%d", smtpPort),
			"--listen", fmt.Sprintf("127.0.0.1:%d", uiPort),
			"--database", filepath.Join(Dir(root), "mail.db"),
			"--smtp-auth-accept-any", "--smtp-auth-allow-insecure",
		},
		LogFile: filepath.Join(paths.Logs(root), "mailpit.log"),
	}
}

// Install downloads the latest Mailpit into <root>/mailpit.
func Install(client *http.Client, root string, progress io.Writer) error {
	if progress == nil {
		progress = io.Discard
	}
	arch := map[string]string{"amd64": "amd64", "arm64": "arm64"}[runtime.GOARCH]
	if arch == "" {
		return fmt.Errorf("no Mailpit build for %s", runtime.GOARCH)
	}
	url := Release + "/mailpit-linux-" + arch + ".tar.gz"
	fmt.Fprintf(progress, "Downloading Mailpit (%s)\n", url)
	resp, err := client.Get(url)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("download Mailpit: %s", resp.Status)
	}
	if err := os.MkdirAll(Dir(root), 0o700); err != nil {
		return err
	}
	gz, err := gzip.NewReader(resp.Body)
	if err != nil {
		return err
	}
	tr := tar.NewReader(gz)
	for {
		hdr, err := tr.Next()
		if err == io.EOF {
			return errors.New("the Mailpit download has no mailpit binary")
		}
		if err != nil {
			return err
		}
		if filepath.Base(hdr.Name) != "mailpit" || hdr.Typeflag != tar.TypeReg {
			continue
		}
		dest := filepath.Join(Dir(root), "mailpit")
		tmp := dest + ".new"
		out, err := os.OpenFile(tmp, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o755)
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
		if err := os.Rename(tmp, dest); err != nil {
			return err
		}
		fmt.Fprintf(progress, "Mailpit installed in %s\n", dest)
		return nil
	}
}

// Check asks the web port whether Mailpit is the one answering: its API
// reports a version. Another mail catcher on the same port fails this.
func Check(uiPort int) error {
	c := &http.Client{Timeout: 2 * time.Second}
	resp, err := c.Get(fmt.Sprintf("http://127.0.0.1:%d/api/v1/info", uiPort))
	if err != nil {
		return fmt.Errorf("Mailpit's web page (port %d) doesn't answer: %v", uiPort, err)
	}
	defer resp.Body.Close()
	var info struct {
		Version string `json:"Version"`
	}
	if resp.StatusCode != http.StatusOK || json.NewDecoder(resp.Body).Decode(&info) != nil || info.Version == "" {
		return fmt.Errorf("something other than Mailpit answers on port %d (%s); another mail catcher may be running in WSL", uiPort, resp.Status)
	}
	return nil
}
