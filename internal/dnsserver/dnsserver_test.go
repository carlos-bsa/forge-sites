package dnsserver

import (
	"testing"

	"github.com/miekg/dns"
)

func query(t *testing.T, addr, name string, qtype uint16) *dns.Msg {
	t.Helper()
	m := new(dns.Msg)
	m.SetQuestion(dns.Fqdn(name), qtype)
	in, err := dns.Exchange(m, addr)
	if err != nil {
		t.Fatal(err)
	}
	return in
}

func TestServer(t *testing.T) {
	s := New("test")
	addr := "127.0.0.1:53999"
	if err := s.Start(addr); err != nil {
		t.Skip("cannot bind:", err)
	}
	defer s.Stop()

	for _, name := range []string{"acme.test", "sub.Acme.TEST", "test"} {
		in := query(t, addr, name, dns.TypeA)
		if in.Rcode != dns.RcodeSuccess || len(in.Answer) != 1 || in.Answer[0].(*dns.A).A.String() != "127.0.0.1" {
			t.Fatalf("%s: %v", name, in)
		}
	}
	if in := query(t, addr, "acme.test", dns.TypeAAAA); in.Rcode != dns.RcodeSuccess || len(in.Answer) != 0 {
		t.Fatalf("AAAA: %v", in)
	}
	if in := query(t, addr, "example.com", dns.TypeA); in.Rcode != dns.RcodeRefused {
		t.Fatalf("outside the TLD should be refused: %v", in)
	}
	if in := query(t, addr, "attest", dns.TypeA); in.Rcode != dns.RcodeRefused {
		t.Fatalf("suffix match without a dot: %v", in)
	}
}
