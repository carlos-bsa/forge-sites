package wpconfig

import (
	"strings"
	"testing"
)

// A file SiteMan wrote (0.21.0 and older) is still ours, and its block is
// replaced by one under the new markers, keeping the user's own lines.
func TestRenderReplacesSiteManBlock(t *testing.T) {
	old := []byte("<?php\n// BEGIN SiteMan: old\ndefine('DB_NAME', 'x');\n// END SiteMan\n// mine\n")
	if !ours(old) {
		t.Fatal("SiteMan's file not recognised")
	}
	got := string(Render(old, Values{DBName: "acme"}))
	if strings.Contains(got, "SiteMan") || !strings.Contains(got, begin) || !strings.Contains(got, "// mine") {
		t.Fatalf("got:\n%s", got)
	}
}
