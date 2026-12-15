// Package node manages Node.js through nvm, which the team already uses:
// ForgeSites checks nvm is there (and can install it), lists the installed
// versions, installs and uninstalls them and sets nvm's default. nvm is a
// shell function, so each action runs bash with nvm.sh sourced.
package node

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

// NVMInstallURL is nvm's official install script, pinned to a release.
var NVMInstallURL = "https://raw.githubusercontent.com/nvm-sh/nvm/v0.40.3/install.sh"

// Dir is nvm's folder: $NVM_DIR, else ~/.nvm.
func Dir() string {
	if d := os.Getenv("NVM_DIR"); d != "" {
		return d
	}
	home, _ := os.UserHomeDir()
	return filepath.Join(home, ".nvm")
}

// HasNVM reports whether nvm is installed.
func HasNVM() bool {
	_, err := os.Stat(filepath.Join(Dir(), "nvm.sh"))
	return err == nil
}

var versionDir = regexp.MustCompile(`^v(\d+)\.(\d+)\.(\d+)$`)

// Installed lists the installed Node versions (v20.11.1 ...), newest first.
func Installed() []string {
	entries, err := os.ReadDir(filepath.Join(Dir(), "versions", "node"))
	if err != nil {
		return nil
	}
	var out []string
	for _, e := range entries {
		if e.IsDir() && versionDir.MatchString(e.Name()) {
			out = append(out, e.Name())
		}
	}
	sort.Slice(out, func(i, j int) bool { return Less(out[j], out[i]) })
	return out
}

// Less compares v1.2.3 versions.
func Less(a, b string) bool {
	pa, pb := parts(a), parts(b)
	for i := range 3 {
		if pa[i] != pb[i] {
			return pa[i] < pb[i]
		}
	}
	return false
}

func parts(v string) [3]int {
	var p [3]int
	for i, s := range strings.SplitN(strings.TrimPrefix(v, "v"), ".", 3) {
		p[i], _ = strconv.Atoi(s)
	}
	return p
}

var specRe = regexp.MustCompile(`^(v?\d+(\.\d+){0,2}|lts/\*|lts/[a-z]+|node)$`)

// ValidSpec checks a version as nvm takes it: 20, v20.11.1, lts/iron, node.
func ValidSpec(s string) bool { return specRe.MatchString(s) }

// nvm runs an nvm command in bash and returns its output.
func nvm(w io.Writer, args ...string) (string, error) {
	if !HasNVM() {
		return "", errors.New("nvm isn't installed")
	}
	script := `export NVM_DIR="$1"; shift; . "$NVM_DIR/nvm.sh" --no-use && nvm "$@"`
	cmd := exec.Command("bash", append([]string{"-c", script, "nvm", Dir()}, args...)...)
	cmd.Env = append(os.Environ(), "NVM_NO_COLORS=1", "TERM=dumb")
	var buf bytes.Buffer
	if w != nil {
		cmd.Stdout, cmd.Stderr = io.MultiWriter(&buf, w), io.MultiWriter(&buf, w)
	} else {
		cmd.Stdout, cmd.Stderr = &buf, &buf
	}
	if err := cmd.Run(); err != nil {
		return buf.String(), fmt.Errorf("nvm %s: %v: %s", strings.Join(args, " "), err, lastLine(buf.String()))
	}
	return buf.String(), nil
}

func lastLine(s string) string {
	lines := strings.Split(strings.TrimSpace(s), "\n")
	return strings.TrimSpace(lines[len(lines)-1])
}

// Status is nvm's state for the app.
type Status struct {
	NVM       bool     `json:"nvm"`
	NVMDir    string   `json:"nvm_dir"`
	Version   string   `json:"version,omitempty"` // nvm's own version
	Installed []string `json:"installed"`
	Default   string   `json:"default,omitempty"`       // what the default alias resolves to
	DefaultAs string   `json:"default_alias,omitempty"` // what it says (20, lts/*)
	Error     string   `json:"error,omitempty"`
}

// GetStatus reads nvm's state.
func GetStatus() Status {
	st := Status{NVM: HasNVM(), NVMDir: Dir(), Installed: Installed()}
	if !st.NVM {
		return st
	}
	if out, err := nvm(nil, "--version"); err == nil {
		st.Version = strings.TrimSpace(out)
	} else {
		st.Error = err.Error()
	}
	if data, err := os.ReadFile(filepath.Join(Dir(), "alias", "default")); err == nil {
		st.DefaultAs = strings.TrimSpace(string(data))
		if out, err := nvm(nil, "version", "default"); err == nil {
			if v := strings.TrimSpace(out); versionDir.MatchString(v) {
				st.Default = v
			}
		}
	}
	return st
}

// Available lists the newest release of each major nvm can install, LTS
// lines only unless all, newest first.
func Available(all bool) ([]string, error) {
	args := []string{"ls-remote", "--no-colors"}
	if !all {
		args = append(args, "--lts")
	}
	out, err := nvm(nil, args...)
	if err != nil {
		return nil, err
	}
	return newestPerMajor(out), nil
}

var remoteRe = regexp.MustCompile(`v(\d+)\.\d+\.\d+`)

func newestPerMajor(out string) []string {
	best := map[string]string{}
	for _, line := range strings.Split(out, "\n") {
		v := remoteRe.FindString(line)
		if v == "" {
			continue
		}
		major := remoteRe.FindStringSubmatch(v)[1]
		if cur, ok := best[major]; !ok || Less(cur, v) {
			best[major] = v
		}
	}
	var list []string
	for _, v := range best {
		list = append(list, v)
	}
	sort.Slice(list, func(i, j int) bool { return Less(list[j], list[i]) })
	return list
}

// Install installs a version; the first one installed becomes the default.
func Install(w io.Writer, spec string) error {
	if !ValidSpec(spec) {
		return fmt.Errorf("invalid Node version %q", spec)
	}
	first := len(Installed()) == 0
	if _, err := nvm(w, "install", spec); err != nil {
		return err
	}
	if first {
		return SetDefault(w, spec)
	}
	return nil
}

// Uninstall removes an installed version. The default can't be removed.
func Uninstall(w io.Writer, version string) error {
	if !versionDir.MatchString(version) {
		return fmt.Errorf("name an installed version such as v20.11.1, not %q", version)
	}
	if st := GetStatus(); st.Default == version {
		return fmt.Errorf("%s is the default; make another version the default first", version)
	}
	_, err := nvm(w, "uninstall", version)
	return err
}

// SetDefault points nvm's default alias at a version.
func SetDefault(w io.Writer, spec string) error {
	if !ValidSpec(spec) {
		return fmt.Errorf("invalid Node version %q", spec)
	}
	_, err := nvm(w, "alias", "default", spec)
	return err
}

// InstallNVM runs nvm's official install script (it also adds nvm to
// ~/.bashrc).
func InstallNVM(w io.Writer) error {
	if HasNVM() {
		fmt.Fprintln(w, "nvm is already installed in", Dir())
		return nil
	}
	if _, err := exec.LookPath("curl"); err != nil {
		return errors.New("curl is missing")
	}
	fmt.Fprintln(w, "Installing nvm from", NVMInstallURL)
	cmd := exec.Command("bash", "-c", `set -o pipefail; curl -fsSL "$1" | bash`, "install", NVMInstallURL)
	cmd.Stdout, cmd.Stderr = w, w
	cmd.Env = append(os.Environ(), "PROFILE="+profile())
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("installing nvm failed: %v", err)
	}
	return nil
}

func profile() string {
	home, _ := os.UserHomeDir()
	return filepath.Join(home, ".bashrc")
}
