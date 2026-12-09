package multisite

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRead(t *testing.T) {
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "wp-config.php"), []byte(`<?php
$table_prefix = 'sr_';
// define('MULTISITE', false);
define( 'WP_ALLOW_MULTISITE', true );
define( 'MULTISITE', true );
define( 'SUBDOMAIN_INSTALL', true );
define( 'DOMAIN_CURRENT_SITE', 'sandridge.com' );
`), 0o644)
	c := Read(dir)
	if !c.Multisite || !c.Subdomain || c.Domain != "sandridge.com" || c.Prefix != "sr_" {
		t.Fatalf("%+v", c)
	}
	os.WriteFile(filepath.Join(dir, "wp-config.php"), []byte(`<?php
define('MULTISITE', true);
define('DOMAIN_CURRENT_SITE', $_SERVER['HTTP_HOST']);
`), 0o644)
	if c := Read(dir); !c.Multisite || c.Domain != "" || c.Prefix != "wp_" {
		t.Fatalf("computed domain: %+v", c)
	}
	os.WriteFile(filepath.Join(dir, "wp-config.php"), []byte("<?php\n/* define('MULTISITE', true); */\n"), 0o644)
	if Read(dir).Multisite {
		t.Fatal("commented out")
	}
}

func TestToLocalAndBack(t *testing.T) {
	for _, c := range [][2]string{
		{"sandridge.com", "sandridge.test"},
		{"www.sandridge.com", "sandridge.test"},
		{"es.sandridge.com", "es.sandridge.test"},
		{"brand.com", "brand.sandridge.test"},
		{"www.other-brand.co.uk", "other-brand.sandridge.test"},
	} {
		if got := ToLocal(c[0], "sandridge.com", "sandridge.test"); got != c[1] {
			t.Errorf("ToLocal(%s) = %s, want %s", c[0], got, c[1])
		}
	}
	if got := ToLocal("es.live-sandridge.pantheonsite.io", "live-sandridge.pantheonsite.io", "sandridge.test"); got != "es.sandridge.test" {
		t.Error(got)
	}
	if got := ToRemote("es.sandridge.test", "sandridge.test", "dev-sandridge.pantheonsite.io"); got != "es.dev-sandridge.pantheonsite.io" {
		t.Error(got)
	}
	if got := ToRemote("sandridge.test", "sandridge.test", "dev-x.io"); got != "dev-x.io" {
		t.Error(got)
	}
}

func TestPairsAndSQL(t *testing.T) {
	p := Pairs([]string{"sandridge.com", "es.sandridge.com", "bad'domain.com", "es.sandridge.com"},
		func(d string) string { return ToLocal(d, "sandridge.com", "sandridge.test") })
	if len(p) != 2 || p[0][0] != "es.sandridge.com" {
		t.Fatalf("%v", p)
	}
	sql := DomainSQL("wp_", p)
	if !strings.Contains(sql, "UPDATE `wp_blogs` SET domain='es.sandridge.test' WHERE domain='es.sandridge.com';") || strings.Contains(sql, "bad") {
		t.Fatal(sql)
	}
}
