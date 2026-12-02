package web

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestCaddyfileAdapts(t *testing.T) {
	cf := Caddyfile(Options{HTTPPort: 8080, HTTPSPort: 8443, Storage: "/tmp/siteman caddy", LogDir: "/tmp/logs", MailUI: 8025, TLD: "test"}, []Site{
		{Name: "acme", Domains: []string{"acme.test", "acme-admin.test"}, Root: "/var/www/websites/acme/web", Socket: "/run/php83.sock", Secure: true, WordPress: true},
		{Name: "plain", Domains: []string{"plain.test"}, Root: "/var/www/websites/plain"},
	})
	for _, want := range []string{"https://acme.test, https://*.acme.test, https://acme-admin.test {", "php_fastcgi unix//run/php83.sock", "http://plain.test, http://*.plain.test {", `storage file_system "/tmp/siteman caddy"`} {
		if !strings.Contains(cf, want) {
			t.Errorf("missing %q in\n%s", want, cf)
		}
	}
	out, err := Adapt(cf)
	if err != nil {
		t.Fatalf("adapt: %v\n%s", err, cf)
	}
	if !json.Valid(out) {
		t.Fatal("adapted config is not JSON")
	}
}

func TestSecureSiteRedirectsHTTP(t *testing.T) {
	out := Caddyfile(Options{HTTPPort: 80, HTTPSPort: 443, TLD: "test", Storage: "/tmp/caddy"},
		[]Site{{Name: "acme", Domains: []string{"acme.test"}, Root: "/srv/acme", Secure: true}})
	if !strings.Contains(out, "http://acme.test, http://*.acme.test {\n\tredir https://{host}{uri} 308\n}") {
		t.Fatalf("no HTTP redirect for secure site:\n%s", out)
	}
	if _, err := Adapt(out); err != nil {
		t.Fatal(err)
	}
}
