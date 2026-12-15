// Package dnsserver answers every name under the local TLD (".test") with
// 127.0.0.1.
//
// The daemon runs it on 127.0.0.1:53535 for systemd-resolved (Linux), and
// the Windows helper runs the same code on 127.0.0.1:53 behind an NRPT rule,
// so Windows browsers send only .test lookups to it. Other names are refused:
// it is never anyone's general resolver.
package dnsserver

import (
	"net"
	"strings"
	"sync"

	"github.com/miekg/dns"
)

// Server serves one TLD.
type Server struct {
	TLD  string // "test"
	IPv4 net.IP // the answer, 127.0.0.1
	TTL  uint32

	mu      sync.Mutex
	servers []*dns.Server
}

// New returns a server answering *.tld with 127.0.0.1.
func New(tld string) *Server {
	return &Server{TLD: strings.Trim(strings.ToLower(tld), "."), IPv4: net.IPv4(127, 0, 0, 1), TTL: 60}
}

// ServeDNS implements dns.Handler.
func (s *Server) ServeDNS(w dns.ResponseWriter, req *dns.Msg) {
	_ = w.WriteMsg(s.Answer(req))
}

// Answer builds the reply to req.
func (s *Server) Answer(req *dns.Msg) *dns.Msg {
	m := new(dns.Msg)
	m.SetReply(req)
	m.Authoritative = true
	m.RecursionAvailable = false
	if len(req.Question) != 1 {
		m.Rcode = dns.RcodeFormatError
		return m
	}
	q := req.Question[0]
	name := strings.ToLower(q.Name)
	suffix := "." + s.TLD + "."
	if name != s.TLD+"." && !strings.HasSuffix(name, suffix) {
		m.Authoritative = false
		m.Rcode = dns.RcodeRefused
		return m
	}
	hdr := dns.RR_Header{Name: q.Name, Class: dns.ClassINET, Ttl: s.TTL}
	switch q.Qtype {
	case dns.TypeA, dns.TypeANY:
		hdr.Rrtype = dns.TypeA
		m.Answer = append(m.Answer, &dns.A{Hdr: hdr, A: s.IPv4.To4()})
	default:
		// No AAAA on purpose: browsers then use 127.0.0.1, which WSL forwards
		// reliably. The name exists, so this is NOERROR with an SOA.
		m.Ns = append(m.Ns, s.soa())
	}
	return m
}

func (s *Server) soa() dns.RR {
	return &dns.SOA{
		Hdr:    dns.RR_Header{Name: s.TLD + ".", Rrtype: dns.TypeSOA, Class: dns.ClassINET, Ttl: s.TTL},
		Ns:     "ns.forgesites." + s.TLD + ".",
		Mbox:   "hostmaster.forgesites." + s.TLD + ".",
		Serial: 1, Refresh: 3600, Retry: 600, Expire: 86400, Minttl: s.TTL,
	}
}

// Start listens on addr ("127.0.0.1:53535") over UDP and TCP. It returns
// once both sockets are bound.
func (s *Server) Start(addr string) error {
	pc, err := net.ListenPacket("udp", addr)
	if err != nil {
		return err
	}
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		pc.Close()
		return err
	}
	udp := &dns.Server{PacketConn: pc, Handler: s}
	tcp := &dns.Server{Listener: ln, Handler: s}
	s.mu.Lock()
	s.servers = append(s.servers, udp, tcp)
	s.mu.Unlock()
	go udp.ActivateAndServe()
	go tcp.ActivateAndServe()
	return nil
}

// Stop closes every listener.
func (s *Server) Stop() {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, srv := range s.servers {
		_ = srv.Shutdown()
	}
	s.servers = nil
}
