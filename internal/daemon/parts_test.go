package daemon

import (
	"io"
	"log"
	"net/http/httptest"
	"strings"
	"testing"

	"forgesites/internal/config"
)

type fakeWeb struct{ applied, stopped int }

func (f *fakeWeb) Apply(string) error { f.applied++; return nil }
func (f *fakeWeb) Stop() error        { f.stopped++; return nil }

func TestPartsSwitch(t *testing.T) {
	root := t.TempDir()
	d, err := New(root, log.New(io.Discard, "", 0))
	if err != nil {
		t.Fatal(err)
	}
	fw := &fakeWeb{}
	d.Web = fw
	_ = d.Store.Update(func(c *config.Config) error {
		c.Ports.DNS = 53999
		c.ScanFolders = nil
		return nil
	})
	_ = d.Sync()
	if fw.applied != 1 || d.dns == nil || !d.Status().Parts.Web {
		t.Fatalf("all parts should start: applied=%d dns=%v", fw.applied, d.dns)
	}

	rec := httptest.NewRecorder()
	d.handleParts(rec, httptest.NewRequest("POST", "/v1/parts", strings.NewReader(`{"web":false,"dns":false,"mail":false}`)))
	if rec.Code != 200 {
		t.Fatalf("status %d: %s", rec.Code, rec.Body)
	}
	st := d.Status()
	if fw.stopped != 1 || d.dns != nil || st.Parts.Web || st.Parts.DNS || st.Parts.Mail || !st.Parts.PHP {
		t.Fatalf("after switching off: stopped=%d dns=%v parts=%+v", fw.stopped, d.dns, st.Parts)
	}
	_ = d.Sync()
	if fw.stopped != 1 || fw.applied != 1 {
		t.Fatalf("an off part must stay off quietly: %+v", fw)
	}
	// The choice lasts: a new daemon on the same root starts with them off.
	d2, _ := New(root, log.New(io.Discard, "", 0))
	if p := d2.Status().Parts; p.Web || p.DNS {
		t.Fatalf("not kept: %+v", p)
	}

	rec = httptest.NewRecorder()
	d.handleParts(rec, httptest.NewRequest("POST", "/v1/parts", strings.NewReader(`{"web":true,"dns":true}`)))
	if fw.applied != 2 || d.dns == nil {
		t.Fatalf("back on: %+v dns=%v", fw, d.dns)
	}
	d.dns.Stop()

	rec = httptest.NewRecorder()
	d.handleParts(rec, httptest.NewRequest("POST", "/v1/parts", strings.NewReader(`{"caddy":true}`)))
	if rec.Code != 400 {
		t.Fatalf("unknown part: %d", rec.Code)
	}
}
