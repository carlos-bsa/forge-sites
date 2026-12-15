// Package search runs one Elasticsearch server for every site, when
// switched on (ElasticPress and the like). It is Elastic's own Linux build
// (a tarball with its Java inside), downloaded on the user's click into
// <root>/elasticsearch/<version>, and run by ForgeSites' daemon as the user
// on 127.0.0.1, single node, security off (it is only reachable from this
// computer), with a small memory limit. Each site uses its own index prefix.
package search

import (
	"archive/tar"
	"bufio"
	"compress/gzip"
	"crypto/sha512"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"time"

	"forgesites/internal/paths"
	"forgesites/internal/supervisor"
)

// Lines are the release lines offered, newest first, each with the version
// used when Elastic's version list can't be read.
var Lines = []struct{ Major, Fallback, Label string }{
	{"8", "8.17.0", "Elasticsearch 8 (ElasticPress 4 and 5)"},
	{"7", "7.17.24", "Elasticsearch 7.17 (older ElasticPress, older hosts)"},
}

// Download is where releases come from; VersionsURL lists them. Tests point
// them elsewhere.
var (
	Download    = "https://artifacts.elastic.co/downloads/elasticsearch"
	VersionsURL = "https://artifacts-api.elastic.co/v1/versions"
)

// SpecName is Elasticsearch's supervisor name.
const SpecName = "elasticsearch"

// Heap is the Java memory Elasticsearch gets (min and max).
const Heap = "512m"

// Dir holds every version, their config and data.
func Dir(root string) string { return filepath.Join(root, "elasticsearch") }

func home(root, version string) string { return filepath.Join(Dir(root), version) }

// Installed lists the installed versions, newest first.
func Installed(root string) []string {
	ents, _ := os.ReadDir(Dir(root))
	var out []string
	for _, e := range ents {
		if e.IsDir() && validVersion(e.Name()) {
			if _, err := os.Stat(filepath.Join(home(root, e.Name()), "bin", "elasticsearch")); err == nil {
				out = append(out, e.Name())
			}
		}
	}
	sort.Slice(out, func(i, j int) bool { return newer(out[i], out[j]) })
	return out
}

// Pick is the version to run: want when installed, else the newest.
func Pick(root, want string) string {
	inst := Installed(root)
	for _, v := range inst {
		if v == want {
			return v
		}
	}
	if len(inst) > 0 {
		return inst[0]
	}
	return ""
}

func validVersion(v string) bool {
	parts := strings.Split(v, ".")
	if len(parts) != 3 {
		return false
	}
	for _, p := range parts {
		if _, err := strconv.Atoi(p); err != nil || p == "" {
			return false
		}
	}
	return true
}

func nums(v string) [3]int {
	var n [3]int
	for i, p := range strings.SplitN(v, ".", 3) {
		n[i], _ = strconv.Atoi(p)
	}
	return n
}

func newer(a, b string) bool {
	x, y := nums(a), nums(b)
	for i := range x {
		if x[i] != y[i] {
			return x[i] > y[i]
		}
	}
	return false
}

// Major is "8" for "8.17.0".
func Major(v string) string { m, _, _ := strings.Cut(v, "."); return m }

// Latest finds the newest release of a line ("8" or "7"; 7 means 7.17).
func Latest(client *http.Client, major string) string {
	fallback := ""
	for _, l := range Lines {
		if l.Major == major {
			fallback = l.Fallback
		}
	}
	resp, err := client.Get(VersionsURL)
	if err != nil {
		return fallback
	}
	defer resp.Body.Close()
	var list struct {
		Versions []string `json:"versions"`
	}
	if resp.StatusCode != http.StatusOK || json.NewDecoder(io.LimitReader(resp.Body, 4<<20)).Decode(&list) != nil {
		return fallback
	}
	prefix := major + "."
	if major == "7" {
		prefix = "7.17."
	}
	best := ""
	for _, v := range list.Versions {
		if strings.HasPrefix(v, prefix) && validVersion(v) && (best == "" || newer(v, best)) {
			best = v
		}
	}
	if best == "" {
		return fallback
	}
	return best
}

func arch() (string, error) {
	switch runtime.GOARCH {
	case "amd64":
		return "x86_64", nil
	case "arm64":
		return "aarch64", nil
	}
	return "", fmt.Errorf("no Elasticsearch build for %s", runtime.GOARCH)
}

// Install downloads a release line ("8" or "7") into <root>/elasticsearch,
// checking Elastic's SHA-512, and returns the version installed.
func Install(client *http.Client, root, major string, progress io.Writer) (string, error) {
	if progress == nil {
		progress = io.Discard
	}
	a, err := arch()
	if err != nil {
		return "", err
	}
	version := Latest(client, major)
	if version == "" {
		return "", fmt.Errorf("unknown Elasticsearch line %q (want 8 or 7)", major)
	}
	if _, err := os.Stat(filepath.Join(home(root, version), "bin", "elasticsearch")); err == nil {
		fmt.Fprintf(progress, "Elasticsearch %s is already installed.\n", version)
		return version, nil
	}
	name := fmt.Sprintf("elasticsearch-%s-linux-%s.tar.gz", version, a)
	url := Download + "/" + name
	want, err := expectedSum(client, url+".sha512")
	if err != nil {
		return "", err
	}
	fmt.Fprintf(progress, "Downloading Elasticsearch %s (about 600 MB)\n%s\n", version, url)
	resp, err := client.Get(url)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("download Elasticsearch %s: %s", version, resp.Status)
	}
	if err := os.MkdirAll(Dir(root), 0o700); err != nil {
		return "", err
	}
	// Keep the download first: the sum is checked before anything is unpacked.
	tmp, err := os.CreateTemp(Dir(root), "download-*.tar.gz")
	if err != nil {
		return "", err
	}
	defer os.Remove(tmp.Name())
	defer tmp.Close()
	h := sha512.New()
	pr := &progressReader{r: resp.Body, total: resp.ContentLength, w: progress}
	if _, err := io.Copy(io.MultiWriter(tmp, h), pr); err != nil {
		return "", err
	}
	if got := hex.EncodeToString(h.Sum(nil)); got != want {
		return "", fmt.Errorf("the Elasticsearch download is damaged (SHA-512 %s, Elastic says %s); try again", got[:16], want[:16])
	}
	fmt.Fprintln(progress, "Checked. Unpacking...")
	if _, err := tmp.Seek(0, io.SeekStart); err != nil {
		return "", err
	}
	staging := home(root, version) + ".new"
	_ = os.RemoveAll(staging)
	if err := untar(tmp, staging, "elasticsearch-"+version+"/"); err != nil {
		_ = os.RemoveAll(staging)
		return "", err
	}
	if _, err := os.Stat(filepath.Join(staging, "bin", "elasticsearch")); err != nil {
		_ = os.RemoveAll(staging)
		return "", errors.New("the Elasticsearch download has no bin/elasticsearch")
	}
	_ = os.RemoveAll(home(root, version))
	if err := os.Rename(staging, home(root, version)); err != nil {
		return "", err
	}
	fmt.Fprintf(progress, "Elasticsearch %s installed in %s\n", version, home(root, version))
	return version, nil
}

func expectedSum(client *http.Client, url string) (string, error) {
	resp, err := client.Get(url)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("Elasticsearch checksum (%s): %s", url, resp.Status)
	}
	b, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
	f := strings.Fields(string(b))
	if len(f) == 0 || len(f[0]) != 128 {
		return "", fmt.Errorf("unexpected checksum file at %s", url)
	}
	return strings.ToLower(f[0]), nil
}

type progressReader struct {
	r            io.Reader
	total, done  int64
	lastReported int64
	w            io.Writer
}

func (p *progressReader) Read(b []byte) (int, error) {
	n, err := p.r.Read(b)
	p.done += int64(n)
	if p.total > 0 {
		if pct := p.done * 100 / p.total; pct/10 > p.lastReported/10 {
			p.lastReported = pct
			fmt.Fprintf(p.w, "  %d%% (%d of %d MB)\n", pct, p.done>>20, p.total>>20)
		}
	}
	return n, err
}

// untar unpacks a .tar.gz into dest, dropping strip from every name.
// Nothing may land outside dest.
func untar(r io.Reader, dest, strip string) error {
	gz, err := gzip.NewReader(r)
	if err != nil {
		return err
	}
	tr := tar.NewReader(gz)
	inside := func(p string) bool {
		rel, err := filepath.Rel(dest, p)
		return err == nil && rel != ".." && !strings.HasPrefix(rel, "../")
	}
	for {
		hdr, err := tr.Next()
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return err
		}
		name := strings.TrimPrefix(hdr.Name, "./")
		if !strings.HasPrefix(name, strip) {
			continue
		}
		name = strings.TrimPrefix(name, strip)
		if name == "" {
			continue
		}
		target := filepath.Join(dest, filepath.FromSlash(name))
		if !inside(target) {
			return fmt.Errorf("unsafe path in the download: %s", hdr.Name)
		}
		mode := os.FileMode(hdr.Mode).Perm()
		switch hdr.Typeflag {
		case tar.TypeDir:
			if err := os.MkdirAll(target, mode|0o700); err != nil {
				return err
			}
		case tar.TypeReg:
			if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
				return err
			}
			f, err := os.OpenFile(target, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, mode|0o600)
			if err != nil {
				return err
			}
			if _, err := io.Copy(f, tr); err != nil {
				f.Close()
				return err
			}
			if err := f.Close(); err != nil {
				return err
			}
		case tar.TypeSymlink:
			link := hdr.Linkname
			if filepath.IsAbs(link) || !inside(filepath.Join(filepath.Dir(target), link)) {
				return fmt.Errorf("unsafe link in the download: %s -> %s", hdr.Name, link)
			}
			if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
				return err
			}
			_ = os.Remove(target)
			if err := os.Symlink(link, target); err != nil {
				return err
			}
		}
	}
}

// isRoot is swapped in tests.
var isRoot = func() bool { return os.Geteuid() == 0 }

// Prepare writes the config a version runs with (its own folder per major
// version, data kept apart: an index from 7 can't be read by 8 the other
// way round) and returns the process to run.
func Prepare(root, version string, port int) (supervisor.Spec, error) {
	if isRoot() {
		return supervisor.Spec{}, errors.New("Elasticsearch won't run as root; ForgeSites' service runs as your user after Setup")
	}
	h := home(root, version)
	bin := filepath.Join(h, "bin", "elasticsearch")
	if _, err := os.Stat(bin); err != nil {
		return supervisor.Spec{}, fmt.Errorf("Elasticsearch %s is not installed", version)
	}
	conf := filepath.Join(Dir(root), "config-"+version)
	data := filepath.Join(Dir(root), "data-"+Major(version))
	logs := filepath.Join(Dir(root), "logs")
	for _, d := range []string{conf, filepath.Join(conf, "jvm.options.d"), data, logs} {
		if err := os.MkdirAll(d, 0o700); err != nil {
			return supervisor.Spec{}, err
		}
	}
	// Elastic's own files, as they came.
	for _, f := range []string{"jvm.options", "log4j2.properties", "users", "users_roles", "roles.yml", "role_mapping.yml"} {
		dst := filepath.Join(conf, f)
		if _, err := os.Stat(dst); err == nil {
			continue
		}
		if b, err := os.ReadFile(filepath.Join(h, "config", f)); err == nil {
			if err := os.WriteFile(dst, b, 0o600); err != nil {
				return supervisor.Spec{}, err
			}
		}
	}
	yml := Config(version, port, data, logs)
	if err := writeIfChanged(filepath.Join(conf, "elasticsearch.yml"), yml); err != nil {
		return supervisor.Spec{}, err
	}
	if err := writeIfChanged(filepath.Join(conf, "jvm.options.d", "forgesites.options"), "-Xms"+Heap+"\n-Xmx"+Heap+"\n"); err != nil {
		return supervisor.Spec{}, err
	}
	return supervisor.Spec{
		Name: SpecName,
		Path: bin,
		// Its own Java, whatever JAVA_HOME says.
		Env:     []string{"ES_PATH_CONF=" + conf, "ES_JAVA_HOME=", "JAVA_HOME="},
		Dir:     h,
		LogFile: filepath.Join(paths.Logs(root), "elasticsearch.log"),
	}, nil
}

// Config is elasticsearch.yml: one node on 127.0.0.1, no login, no machine
// learning or GeoIP downloads (memory and network a dev box doesn't need),
// and no read-only switch when the disk gets full-ish.
func Config(version string, port int, data, logs string) string {
	return fmt.Sprintf(`# Written by ForgeSites (Elasticsearch %s); rewritten on every start.
cluster.name: forgesites
node.name: forgesites
path.data: %s
path.logs: %s
network.host: 127.0.0.1
http.port: %d
transport.port: %d
discovery.type: single-node
xpack.security.enabled: false
xpack.ml.enabled: false
ingest.geoip.downloader.enabled: false
cluster.routing.allocation.disk.threshold_enabled: false
action.destructive_requires_name: false
`, version, data, logs, port, port+100)
}

func writeIfChanged(path, text string) error {
	if b, err := os.ReadFile(path); err == nil && string(b) == text {
		return nil
	}
	return os.WriteFile(path, []byte(text), 0o600)
}

// Info is what the server says about itself.
type Info struct {
	Version string
	Cluster string
}

// Ping asks Elasticsearch on 127.0.0.1:port for its version.
func Ping(port int, timeout time.Duration) (Info, error) {
	c := &http.Client{Timeout: timeout}
	resp, err := c.Get(fmt.Sprintf("http://127.0.0.1:%d/", port))
	if err != nil {
		return Info{}, err
	}
	defer resp.Body.Close()
	var body struct {
		Cluster string `json:"cluster_name"`
		Version struct {
			Number string `json:"number"`
		} `json:"version"`
	}
	if err := json.NewDecoder(bufio.NewReader(io.LimitReader(resp.Body, 1<<16))).Decode(&body); err != nil || body.Version.Number == "" {
		return Info{}, fmt.Errorf("something other than Elasticsearch answers on port %d (%s)", port, resp.Status)
	}
	return Info{Version: body.Version.Number, Cluster: body.Cluster}, nil
}

// Prefix is a site's index prefix (ElasticPress's EP_INDEX_PREFIX).
func Prefix(site string) string { return site + "-" }

// Indexes lists the index names (system ones, starting with ".", left out).
func Indexes(port int, timeout time.Duration) ([]string, error) {
	c := &http.Client{Timeout: timeout}
	resp, err := c.Get(fmt.Sprintf("http://127.0.0.1:%d/_cat/indices?format=json&h=index", port))
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("list indexes: %s", resp.Status)
	}
	var rows []struct {
		Index string `json:"index"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 8<<20)).Decode(&rows); err != nil {
		return nil, err
	}
	var out []string
	for _, r := range rows {
		if r.Index != "" && !strings.HasPrefix(r.Index, ".") {
			out = append(out, r.Index)
		}
	}
	sort.Strings(out)
	return out, nil
}

// DeleteIndex deletes one index by its exact name.
func DeleteIndex(port int, name string, timeout time.Duration) error {
	if name == "" || strings.ContainsAny(name, "*,/?#") {
		return fmt.Errorf("refusing to delete index %q", name)
	}
	req, _ := http.NewRequest(http.MethodDelete, fmt.Sprintf("http://127.0.0.1:%d/%s", port, name), nil)
	resp, err := (&http.Client{Timeout: timeout}).Do(req)
	if err != nil {
		return err
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK && resp.StatusCode != http.StatusNotFound {
		return fmt.Errorf("delete index %s: %s", name, resp.Status)
	}
	return nil
}
