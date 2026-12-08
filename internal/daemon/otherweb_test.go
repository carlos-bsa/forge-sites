package daemon

import "testing"

func TestParseOtherWeb(t *testing.T) {
	out := "Id=apache2.service\nLoadState=loaded\nActiveState=active\nUnitFileState=enabled\n\nId=nginx.service\nLoadState=not-found\nActiveState=inactive\nUnitFileState=\n\nId=lighttpd.service\nLoadState=loaded\nActiveState=inactive\nUnitFileState=disabled\n"
	got := parseOtherWeb(out)
	if len(got) != 2 || got[0].Label != "Apache" || !got[0].Running || !got[0].Enabled || got[1].Running || got[1].Enabled {
		t.Fatalf("%+v", got)
	}
}
