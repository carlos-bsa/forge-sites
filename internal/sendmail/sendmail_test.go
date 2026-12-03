package sendmail

import (
	"bufio"
	"net"
	"strings"
	"testing"
)

// fakeSMTP accepts one message and returns the envelope and data.
func fakeSMTP(t *testing.T) (string, chan []string) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	got := make(chan []string, 1)
	go func() {
		c, err := ln.Accept()
		if err != nil {
			return
		}
		defer c.Close()
		r := bufio.NewReader(c)
		w := func(s string) { c.Write([]byte(s + "\r\n")) }
		w("220 fake")
		var lines []string
		inData := false
		for {
			l, err := r.ReadString('\n')
			if err != nil {
				return
			}
			l = strings.TrimRight(l, "\r\n")
			if inData {
				if l == "." {
					inData = false
					w("250 ok")
					continue
				}
				lines = append(lines, "DATA "+l)
				continue
			}
			lines = append(lines, l)
			switch {
			case strings.HasPrefix(l, "EHLO"), strings.HasPrefix(l, "HELO"):
				w("250 fake")
			case l == "DATA":
				inData = true
				w("354 go")
			case l == "QUIT":
				w("221 bye")
				got <- lines
				return
			default:
				w("250 ok")
			}
		}
	}()
	return ln.Addr().String(), got
}

func TestRun(t *testing.T) {
	addr, got := fakeSMTP(t)
	msg := "From: WordPress <wp@acme.test>\nTo: a@example.com\nBcc: secret@example.com\nSubject: Hi\n\nHello\n"
	if err := Run(addr, []string{"-t", "-i"}, strings.NewReader(msg)); err != nil {
		t.Fatal(err)
	}
	all := strings.Join(<-got, "\n")
	for _, want := range []string{"MAIL FROM:<wp@acme.test>", "RCPT TO:<a@example.com>", "RCPT TO:<secret@example.com>", "DATA Subject: Hi", "DATA Hello"} {
		if !strings.Contains(all, want) {
			t.Errorf("missing %q in\n%s", want, all)
		}
	}
	if strings.Contains(all, "DATA Bcc") {
		t.Error("Bcc header was sent")
	}
}
