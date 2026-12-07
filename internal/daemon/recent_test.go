package daemon

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestRecentErrors(t *testing.T) {
	file := filepath.Join(t.TempDir(), "php-a.log")
	now := time.Now().UTC()
	stamp := func(d time.Duration) string { return now.Add(-d).Format("02-Jan-2006 15:04:05") + " UTC" }
	log := "[" + stamp(48*time.Hour) + "] PHP Fatal error: old\n" +
		"[" + stamp(time.Hour) + "] PHP Warning: Undefined array key\n" +
		"[" + stamp(time.Hour) + "] PHP Deprecated: something\n" +
		"[" + stamp(time.Hour) + "] PHP Notice: something\n" +
		"[" + stamp(time.Minute) + "] PHP Fatal error: Uncaught Error\n" +
		"Stack trace:\n#0 {main}\n"
	if err := os.WriteFile(file, []byte(log), 0o644); err != nil {
		t.Fatal(err)
	}
	if n := recentErrors(file, now); n != 2 {
		t.Fatalf("recentErrors = %d, want 2", n)
	}
	if n := recentErrors(file, now.Add(72*time.Hour)); n != 0 {
		t.Fatalf("an old file counts %d", n)
	}
	if n := recentErrors(filepath.Join(t.TempDir(), "none.log"), now); n != 0 {
		t.Fatalf("a missing file counts %d", n)
	}
}
