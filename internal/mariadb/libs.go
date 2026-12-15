package mariadb

import (
	"bufio"
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// Older MariaDB tarballs (10.4, 10.5) were built against library names that
// Ubuntu 24.04 renamed: libaio.so.1 is now libaio.so.1t64, and
// libncurses.so.5 / libtinfo.so.5 are gone in favour of .6. For a release
// that needs them, ForgeSites keeps a private folder of symlinks to the new
// names and puts it on LD_LIBRARY_PATH for that version only.

// LibDirs are where the system's libraries are looked up. Tests move it.
var LibDirs = []string{"/usr/lib/x86_64-linux-gnu", "/lib/x86_64-linux-gnu", "/usr/lib/aarch64-linux-gnu", "/usr/lib64", "/usr/lib"}

// renamed maps an old soname to the names it may have now.
var renamed = map[string][]string{
	"libaio.so.1":      {"libaio.so.1t64", "libaio.so.1"},
	"libncurses.so.5":  {"libncurses.so.6"},
	"libncursesw.so.5": {"libncursesw.so.6"},
	"libtinfo.so.5":    {"libtinfo.so.6"},
	"libssl.so.1.1":    nil, // no safe stand-in; reported as missing
}

// missingLibs lists the "not found" sonames in ldd output.
func missingLibs(ldd []byte) []string {
	var out []string
	sc := bufio.NewScanner(bytes.NewReader(ldd))
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if name, rest, ok := strings.Cut(line, " => "); ok && strings.Contains(rest, "not found") {
			out = append(out, strings.TrimSpace(name))
		}
	}
	return out
}

// libEnv returns LD_LIBRARY_PATH for a release whose binaries miss renamed
// libraries, creating the symlink folder; nil when nothing is missing.
func libEnv(root string, r Release) []string {
	if r.System {
		return nil
	}
	var missing []string
	for _, bin := range []string{r.Server, r.Client} {
		if bin == "" {
			continue
		}
		out, _ := exec.Command("ldd", bin).Output()
		missing = append(missing, missingLibs(out)...)
	}
	if len(missing) == 0 {
		return nil
	}
	dir := filepath.Join(r.Base, "forgesites-lib")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil
	}
	linked := false
	for _, name := range missing {
		for _, cand := range renamed[name] {
			if target := findLib(cand); target != "" {
				link := filepath.Join(dir, name)
				_ = os.Remove(link)
				if os.Symlink(target, link) == nil {
					linked = true
				}
				break
			}
		}
	}
	if !linked {
		return nil
	}
	return []string{"LD_LIBRARY_PATH=" + dir}
}

func findLib(name string) string {
	for _, d := range LibDirs {
		p := filepath.Join(d, name)
		if _, err := os.Stat(p); err == nil {
			return p
		}
	}
	return ""
}
