package lando

import (
	"os"
	"path/filepath"
	"testing"
)

func TestFindDB(t *testing.T) {
	app := t.TempDir()
	os.WriteFile(filepath.Join(app, ".lando.yml"), []byte("name: Sand-Ridge\nrecipe: pantheon\n"), 0o644)
	web := filepath.Join(app, "web")
	os.Mkdir(web, 0o755)
	list := parse("sandridge_appserver_1\trunning\t" + app + "\tsandridge\tappserver\tdevwithlando/pantheon-appserver\n" +
		"sandridge_database_1\texited\t\tsandridge\tdatabase\tbitnami/mariadb:10.6\n" +
		"other_database_1\trunning\t/x/other\tother\tdatabase\tbitnami/mariadb\n" +
		"landoproxyhyperion5000gandalfedition_proxy_1\trunning\t\tlandoproxyhyperion5000gandalfedition\tproxy\ttraefik\n")
	if Project(AppName(app)) != "sandridge" || AppDir(web) != app {
		t.Fatalf("project %q dir %q", Project(AppName(app)), AppDir(web))
	}
	c, err := DBContainer(list, web)
	if err != nil || c.Name != "sandridge_database_1" || c.Running() {
		t.Fatalf("%+v %v", c, err)
	}
	if apps := RunningApps(list); len(apps) != 3 || apps[0] != "landoproxyhyperion5000gandalfedition" {
		t.Fatalf("%v", apps)
	}
	if _, err := DBContainer(list, t.TempDir()); err == nil {
		t.Fatal("want no .lando.yml error")
	}
}
