package hostsfile

import (
	"strings"
	"testing"
)

func TestNamesRejectsOutsideTLD(t *testing.T) {
	got := Names("acme.test\nwww.acme.test # main\nevil.com\n1.2.3.4 bank.com\n../x.test\nACME.test\n", "test")
	if strings.Join(got, ",") != "acme.test,www.acme.test" {
		t.Fatal(got)
	}
}

func TestApplyReplacesBlock(t *testing.T) {
	orig := "127.0.0.1 localhost\r\n"
	once := Apply(orig, []string{"acme.test"})
	if !strings.Contains(once, "\r\n127.0.0.1 acme.test\r\n") || !strings.HasPrefix(once, orig) {
		t.Fatalf("%q", once)
	}
	twice := Apply(once, []string{"b.test"})
	if strings.Contains(twice, "acme.test") || strings.Count(twice, begin) != 1 {
		t.Fatalf("%q", twice)
	}
	if Apply(twice, nil) != orig {
		t.Fatalf("remove: %q", Apply(twice, nil))
	}
}
