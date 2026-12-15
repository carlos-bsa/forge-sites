package daemon

import (
	"errors"
	"io"
	"log"
	"strings"
	"testing"

	"forgesites/internal/jobs"
)

func TestStartSyncRefuses(t *testing.T) {
	root := t.TempDir()
	d, err := New(root, log.New(io.Discard, "", 0))
	if err != nil {
		t.Fatal(err)
	}
	d.Jobs, _ = jobs.Open(t.TempDir())
	d.views = []SiteView{{Name: "acme", Pantheon: "acme-pan"}, {Name: "plain"}}
	for _, c := range []struct {
		site, verb, env string
		db, files       bool
		want            string
	}{
		{"acme", "push", "live", true, false, "never pushes to live"},
		{"acme", "pull", "live", false, false, "pick the database"},
		{"acme", "delete", "dev", true, false, "verb must be"},
		{"acme", "pull", "dev; rm -rf /", true, false, "invalid environment"},
		{"plain", "pull", "dev", true, false, "isn't linked"},
		{"nope", "pull", "dev", true, false, "no site"},
	} {
		_, err := d.startSync(c.site, c.verb, c.env, c.db, c.files, true)
		if err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%+v: %v", c, err)
		}
		var he httpError
		if !errors.As(err, &he) || he.code >= 500 {
			t.Errorf("%+v: want a 4xx, got %v", c, err)
		}
	}
}
