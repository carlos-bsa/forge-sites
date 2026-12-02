package config

import (
	"path/filepath"
	"testing"
)

func TestSlug(t *testing.T) {
	for in, want := range map[string]string{"My_Site.com": "my-site-com", "acme": "acme", "--x--": "x"} {
		if got := Slug(in); got != want {
			t.Errorf("Slug(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestStoreRoundTripAndValidate(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.json")
	s, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Update(func(c *Config) error {
		c.Sites = append(c.Sites, Site{Name: "acme", Path: "/x"})
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	err = s.Update(func(c *Config) error {
		c.Sites = append(c.Sites, Site{Name: "other", Path: "/y", Domains: []string{"acme.test"}})
		return nil
	})
	if err == nil {
		t.Fatal("duplicate domain accepted")
	}
	s2, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	if got := s2.Get().Sites; len(got) != 1 || got[0].Name != "acme" {
		t.Fatalf("reloaded %+v", got)
	}
}
