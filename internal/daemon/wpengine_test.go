package daemon

import (
	"testing"

	"forgesites/internal/api"
)

func TestMediaOrigin(t *testing.T) {
	cases := []struct {
		v    SiteView
		want string
	}{
		{SiteView{}, ""},
		{SiteView{Pantheon: "acme"}, "https://live-acme.pantheonsite.io"},
		{SiteView{Pantheon: "acme", WPEngine: []api.WPEngineLink{{Install: "acmeprod", Home: "https://www.acme.com/blog"}}}, "https://www.acme.com"},
		{SiteView{Pantheon: "acme", MediaFrom: "cdn.acme.com"}, "https://cdn.acme.com"},
		{SiteView{WPEngine: []api.WPEngineLink{{Install: "acmeprod"}}}, ""},
	}
	for _, c := range cases {
		if got := mediaOrigin(c.v); got != c.want {
			t.Errorf("%+v: %q, want %q", c.v, got, c.want)
		}
	}
	views := []SiteView{{Name: "a", MediaProxy: true}}
	fillRemote(t.TempDir(), views)
	if len(views[0].Problems) != 1 {
		t.Errorf("no problem for proxy without an address: %v", views[0].Problems)
	}
}
