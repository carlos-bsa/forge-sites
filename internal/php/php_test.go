package php

import (
	"os"
	"path/filepath"
	"testing"
)

func TestSystemDefault(t *testing.T) {
	dir := t.TempDir()
	BinDir = dir
	os.WriteFile(filepath.Join(dir, "php8.2"), []byte("x"), 0o755)
	alt := filepath.Join(dir, "alt-php")
	os.Symlink(filepath.Join(dir, "php8.2"), alt) // like /etc/alternatives/php
	os.Symlink(alt, filepath.Join(dir, "php"))
	if got := SystemDefault(); got != "8.2" {
		t.Fatalf("SystemDefault = %q", got)
	}
}
