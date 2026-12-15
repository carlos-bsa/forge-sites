package pantheon

import (
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"time"
)

// Progress lines end with "\r" so a terminal, and ForgeSites' live window,
// write each update over the last one; the final one ends with "\n".

// heartbeat prints how long a quiet step has been running, every 15
// seconds, until stop is called.
func heartbeat(w io.Writer, what string) (stop func()) {
	done := make(chan struct{})
	start := time.Now()
	go func() {
		t := time.NewTicker(15 * time.Second)
		defer t.Stop()
		for {
			select {
			case <-done:
				return
			case <-t.C:
				fmt.Fprintf(w, "  ... %s, %s so far\n", what, since(start))
			}
		}
	}()
	return func() { close(done) }
}

func since(t time.Time) string {
	d := time.Since(t).Round(time.Second)
	if d < time.Minute {
		return fmt.Sprintf("%ds", int(d.Seconds()))
	}
	return fmt.Sprintf("%dm %02ds", int(d.Minutes()), int(d.Seconds())%60)
}

func mb(n int64) string { return fmt.Sprintf("%.1f MB", float64(n)/(1<<20)) }

// meter counts bytes through a reader or writer and prints progress about
// once a second.
type meter struct {
	w     io.Writer
	label string
	total int64
	n     int64
	start time.Time
	last  time.Time
	shown bool
}

func newMeter(w io.Writer, label string, total int64) *meter {
	now := time.Now()
	return &meter{w: w, label: label, total: total, start: now, last: now}
}

func (m *meter) add(n int) {
	m.n += int64(n)
	if time.Since(m.last) >= time.Second {
		m.last = time.Now()
		m.print("\r")
	}
}

func (m *meter) print(end string) {
	m.shown = true
	rate := float64(m.n) / (1 << 20) / max(time.Since(m.start).Seconds(), 0.001)
	if m.total > 0 {
		pct := int(float64(m.n) * 100 / float64(m.total))
		fmt.Fprintf(m.w, "  %s %d%%  %s of %s  ·  %.1f MB/s%s", m.label, min(pct, 100), mb(m.n), mb(m.total), rate, end)
		return
	}
	fmt.Fprintf(m.w, "  %s %s  ·  %.1f MB/s%s", m.label, mb(m.n), rate, end)
}

// done prints the final line.
func (m *meter) done() {
	if m.total > 0 {
		m.n = max(m.n, m.total)
	}
	fmt.Fprintf(m.w, "  %s done: %s in %s\n", m.label, mb(m.n), since(m.start))
}

type meterReader struct {
	r io.Reader
	m *meter
}

func (r meterReader) Read(p []byte) (int, error) {
	n, err := r.r.Read(p)
	r.m.add(n)
	return n, err
}

// downloadShowing saves url to file, showing its progress.
func downloadShowing(w io.Writer, url, file string) error {
	c := &http.Client{Timeout: 2 * time.Hour}
	resp, err := c.Get(url)
	if err != nil {
		return fmt.Errorf("download: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("download: %s", resp.Status)
	}
	f, err := os.Create(file)
	if err != nil {
		return err
	}
	m := newMeter(w, "Downloaded", resp.ContentLength)
	if _, err := io.Copy(f, meterReader{resp.Body, m}); err != nil {
		f.Close()
		return fmt.Errorf("download: %w", err)
	}
	m.done()
	return f.Close()
}

var errNoBackup = errors.New("no backups available")

// getBackup downloads the environment's latest database backup to file:
// Terminus gives the backup's address and ForgeSites downloads it, so the
// download shows its progress. Old Terminus versions that don't print the
// address download it themselves.
func getBackup(w io.Writer, root, siteEnv, file string) error {
	args := []string{"backup:get", siteEnv, "--element=db"}
	ShowCmd(w, "terminus", args...)
	out, err := Output(root, args...)
	if err != nil {
		if strings.Contains(strings.ToLower(err.Error()), "no backups available") {
			return errNoBackup
		}
		return err
	}
	url := strings.TrimSpace(out)
	if strings.HasPrefix(url, "https://") || strings.HasPrefix(url, "http://") {
		return downloadShowing(w, url, file)
	}
	stop := heartbeat(w, "downloading")
	defer stop()
	return Stream(w, root, "backup:get", siteEnv, "--element=db", "--to="+file)
}

// streamWait is Stream with a heartbeat, for steps that print nothing for
// minutes (backup:create).
func streamWait(w io.Writer, root, what string, args ...string) error {
	stop := heartbeat(w, what)
	defer stop()
	return Stream(w, root, args...)
}
