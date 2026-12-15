//go:build !windows

// Command siteman-helper is the Windows side of ForgeSites' .test names. It only
// builds for Windows; see main_windows.go.
package main

import (
	"fmt"
	"os"
)

func main() {
	fmt.Fprintln(os.Stderr, "siteman-helper runs on Windows only")
	os.Exit(1)
}
