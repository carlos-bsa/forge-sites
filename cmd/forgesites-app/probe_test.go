package main

import "testing"

func TestParseProbe(t *testing.T) {
	s := parseProbe("user=carlos\ndir=/home/carlos/.local/share/forgesites\ntoken=abc\nport=53590\nsha=ff\nsystemd=1\nunit=1\nactive=inactive\n")
	if s.User != "carlos" || s.Token != "abc" || s.APIPort != 53590 || s.SHA != "ff" || !s.Unit || s.Active {
		t.Fatalf("got %+v", s)
	}
	s = parseProbe("user=c\ndir=/x\ntoken=\nport=\nsystemd=1\nactive=active\n")
	if s.APIPort != 53581 || !s.Active || s.Unit || s.Token != "" {
		t.Fatalf("got %+v", s)
	}
	if s := parseProbe("user=c\n"); !s.Active || !s.Unit {
		t.Fatalf("no systemd should try the API: %+v", s)
	}
}
