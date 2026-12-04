package node

import (
	"bytes"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

// fakeNVM is an nvm.sh whose nvm function acts on folders like nvm does.
const fakeNVM = `nvm() {
  case "$1" in
  --version) echo 0.40.3 ;;
  install) v="v$2.0.0"; case "$2" in v*) v="$2";; esac; mkdir -p "$NVM_DIR/versions/node/$v"; echo "Now using node $v" ;;
  uninstall) rm -rf "$NVM_DIR/versions/node/$2"; echo "Uninstalled node $2" ;;
  alias) mkdir -p "$NVM_DIR/alias"; echo "$3" > "$NVM_DIR/alias/default"; echo "default -> $3" ;;
  version) a=$(cat "$NVM_DIR/alias/default"); ls "$NVM_DIR/versions/node" | grep "^v$a\|^$a" | sort -V | tail -1 ;;
  ls-remote) printf '       v18.20.3   (LTS: Hydrogen)\n       v18.20.4   (Latest LTS: Hydrogen)\n->     v20.11.1   (LTS: Iron)\n       v20.18.0   (Latest LTS: Iron)\n       v22.12.0   (Latest LTS: Jod)\n' ;;
  *) echo "unknown $1" >&2; return 1 ;;
  esac
}
`

func TestNVM(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("NVM_DIR", dir)
	if HasNVM() {
		t.Fatal("nvm found in an empty folder")
	}
	os.WriteFile(filepath.Join(dir, "nvm.sh"), []byte(fakeNVM), 0o644)
	var out bytes.Buffer
	if err := Install(&out, "20"); err != nil {
		t.Fatalf("%v\n%s", err, out.String())
	}
	if err := Install(&out, "v22.12.0"); err != nil {
		t.Fatal(err)
	}
	st := GetStatus()
	if !st.NVM || st.Version != "0.40.3" || !reflect.DeepEqual(st.Installed, []string{"v22.12.0", "v20.0.0"}) || st.Default != "v20.0.0" || st.DefaultAs != "20" {
		t.Fatalf("status = %+v", st)
	}
	if err := Uninstall(&out, "v20.0.0"); err == nil || !strings.Contains(err.Error(), "default") {
		t.Fatalf("uninstalled the default: %v", err)
	}
	if err := SetDefault(&out, "v22.12.0"); err != nil {
		t.Fatal(err)
	}
	if err := Uninstall(&out, "v20.0.0"); err != nil {
		t.Fatal(err)
	}
	if got := Installed(); !reflect.DeepEqual(got, []string{"v22.12.0"}) {
		t.Fatalf("installed = %v", got)
	}
	av, err := Available(false)
	if err != nil || !reflect.DeepEqual(av, []string{"v22.12.0", "v20.18.0", "v18.20.4"}) {
		t.Fatalf("available = %v, %v", av, err)
	}
	if ValidSpec("20; rm -rf /") || !ValidSpec("lts/iron") || !ValidSpec("v20.1.2") {
		t.Fatal("ValidSpec")
	}
}
