package adminer

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestWrite(t *testing.T) {
	root := t.TempDir()
	l := Login{Host: "127.0.0.1", Port: 3306, User: "forgesites", Password: "easy"}
	if err := Write(root, l); err != nil {
		t.Fatal(err)
	}
	data, _ := os.ReadFile(filepath.Join(Dir(root), "login.json"))
	var got Login
	if json.Unmarshal(data, &got) != nil || got != l {
		t.Fatalf("login.json %s", data)
	}
	a, _ := os.ReadFile(filepath.Join(Dir(root), "adminer.php"))
	if !strings.Contains(string(a[:600]), "@version "+Version) {
		t.Fatal("embedded adminer.php isn't version", Version)
	}
	if err := Write(root, l); err != nil { // again: no change
		t.Fatal(err)
	}
	if php, err := exec.LookPath("php"); err == nil {
		out, err := exec.Command(php, "-l", filepath.Join(Dir(root), "index.php")).CombinedOutput()
		if err != nil {
			t.Fatalf("index.php: %s", out)
		}
	}
}
