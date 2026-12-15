package paths

import (
	"os"
	"path/filepath"
	"testing"
)

func TestPickKeepsSiteManFolderUntilMoved(t *testing.T) {
	base := t.TempDir()
	if got := pick(base); got != filepath.Join(base, "forgesites") {
		t.Fatalf("new install: %s", got)
	}
	os.Mkdir(filepath.Join(base, "siteman"), 0o700)
	if got := pick(base); got != filepath.Join(base, "siteman") {
		t.Fatalf("before the move: %s", got)
	}
	os.Rename(filepath.Join(base, "siteman"), filepath.Join(base, "forgesites"))
	os.Symlink("forgesites", filepath.Join(base, "siteman"))
	if got := pick(base); got != filepath.Join(base, "forgesites") {
		t.Fatalf("after the move: %s", got)
	}
}
