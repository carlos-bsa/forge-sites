package search

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"crypto/sha512"
	"encoding/hex"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func tarball(t *testing.T, files map[string]string, links map[string]string) []byte {
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gz)
	for name, body := range files {
		mode := int64(0o644)
		if strings.Contains(name, "/bin/") {
			mode = 0o755
		}
		if err := tw.WriteHeader(&tar.Header{Name: name, Mode: mode, Size: int64(len(body)), Typeflag: tar.TypeReg}); err != nil {
			t.Fatal(err)
		}
		tw.Write([]byte(body))
	}
	for name, to := range links {
		tw.WriteHeader(&tar.Header{Name: name, Linkname: to, Typeflag: tar.TypeSymlink, Mode: 0o777})
	}
	tw.Close()
	gz.Close()
	return buf.Bytes()
}

func serve(t *testing.T, version string, body []byte, badSum bool) {
	sum := sha512.Sum512(body)
	hexSum := hex.EncodeToString(sum[:])
	if badSum {
		hexSum = strings.Repeat("0", 128)
	}
	mux := http.NewServeMux()
	mux.HandleFunc("/versions", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprintf(w, `{"versions":["7.17.1","%s","8.99.0-SNAPSHOT","9.0.0"]}`, version)
	})
	mux.HandleFunc("/dl/", func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, ".sha512") {
			fmt.Fprintf(w, "%s  %s\n", hexSum, filepath.Base(strings.TrimSuffix(r.URL.Path, ".sha512")))
			return
		}
		if !strings.Contains(r.URL.Path, "elasticsearch-"+version+"-linux-") {
			http.NotFound(w, r)
			return
		}
		w.Write(body)
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	oldD, oldV := Download, VersionsURL
	Download, VersionsURL = srv.URL+"/dl", srv.URL+"/versions"
	t.Cleanup(func() { Download, VersionsURL = oldD, oldV })
}

func TestInstallAndPrepare(t *testing.T) {
	root := t.TempDir()
	v := "8.20.1"
	serve(t, v, tarball(t, map[string]string{
		"elasticsearch-" + v + "/bin/elasticsearch":           "#!/bin/sh\n",
		"elasticsearch-" + v + "/config/jvm.options":          "-Xss1m\n",
		"elasticsearch-" + v + "/config/log4j2.properties":    "x=1\n",
		"elasticsearch-" + v + "/config/elasticsearch.yml":    "ignored: true\n",
		"elasticsearch-" + v + "/jdk/legal/java.base/LICENSE": "l\n",
	}, map[string]string{
		"elasticsearch-" + v + "/jdk/legal/java.sql/LICENSE": "../java.base/LICENSE",
	}), false)
	got, err := Install(http.DefaultClient, root, "8", nil)
	if err != nil {
		t.Fatal(err)
	}
	if got != v {
		t.Fatalf("installed %s, want the newest 8.x %s", got, v)
	}
	if inst := Installed(root); len(inst) != 1 || inst[0] != v {
		t.Fatalf("Installed = %v", inst)
	}
	if st, _ := os.Stat(filepath.Join(Dir(root), v, "bin", "elasticsearch")); st.Mode()&0o100 == 0 {
		t.Fatal("bin/elasticsearch is not executable")
	}
	isRoot = func() bool { return true }
	if _, err := Prepare(root, v, 9200); err == nil {
		t.Fatal("Prepare must refuse root")
	}
	isRoot = func() bool { return false }
	defer func() { isRoot = func() bool { return os.Geteuid() == 0 } }()
	spec, err := Prepare(root, v, 9201)
	if err != nil {
		t.Fatal(err)
	}
	conf := filepath.Join(Dir(root), "config-"+v)
	yml, _ := os.ReadFile(filepath.Join(conf, "elasticsearch.yml"))
	for _, want := range []string{"http.port: 9201", "transport.port: 9301", "network.host: 127.0.0.1", "xpack.security.enabled: false", "discovery.type: single-node"} {
		if !strings.Contains(string(yml), want) {
			t.Errorf("elasticsearch.yml lacks %q:\n%s", want, yml)
		}
	}
	if b, _ := os.ReadFile(filepath.Join(conf, "jvm.options")); string(b) != "-Xss1m\n" {
		t.Errorf("jvm.options not copied: %q", b)
	}
	if b, _ := os.ReadFile(filepath.Join(conf, "jvm.options.d", "forgesites.options")); !strings.Contains(string(b), "-Xmx512m") {
		t.Errorf("heap: %q", b)
	}
	if spec.Env[0] != "ES_PATH_CONF="+conf {
		t.Errorf("env %v", spec.Env)
	}
}

func TestInstallBadSum(t *testing.T) {
	root := t.TempDir()
	v := "7.17.30"
	serve(t, v, tarball(t, map[string]string{"elasticsearch-" + v + "/bin/elasticsearch": "x"}, nil), true)
	if _, err := Install(http.DefaultClient, root, "7", nil); err == nil || !strings.Contains(err.Error(), "damaged") {
		t.Fatalf("want a damaged download, got %v", err)
	}
	if len(Installed(root)) != 0 {
		t.Fatal("a damaged download was installed")
	}
}

func TestUntarRefusesEscapes(t *testing.T) {
	for _, links := range []map[string]string{
		{"e/x": "../../outside"},
		{"e/x": "/etc/passwd"},
	} {
		body := tarball(t, map[string]string{"e/bin/elasticsearch": "x"}, links)
		if err := untar(bytes.NewReader(body), t.TempDir(), "e/"); err == nil {
			t.Errorf("link %v accepted", links)
		}
	}
	body := tarball(t, map[string]string{"e/../../evil": "x"}, nil)
	if err := untar(bytes.NewReader(body), filepath.Join(t.TempDir(), "d"), "e/"); err == nil {
		t.Error("path escape accepted")
	}
}

func TestLatestFallback(t *testing.T) {
	old := VersionsURL
	VersionsURL = "http://127.0.0.1:1/none"
	defer func() { VersionsURL = old }()
	if v := Latest(http.DefaultClient, "7"); v != Lines[1].Fallback {
		t.Fatalf("fallback %s", v)
	}
}
