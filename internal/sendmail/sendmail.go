// Package sendmail is `forgesites sendmail`, PHP's sendmail_path: it reads one
// message on stdin and hands it to Mailpit over SMTP, so mail() never sends
// real email.
package sendmail

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"net/mail"
	"net/smtp"
	"strings"
)

// Run sends the message in r to the SMTP server at addr. args are
// sendmail's: -t reads the recipients from the headers, -f sets the sender,
// other options are ignored, the rest are recipients.
func Run(addr string, args []string, r io.Reader) error {
	var from string
	var to []string
	headers := false
	for i := 0; i < len(args); i++ {
		a := args[i]
		switch {
		case a == "-t":
			headers = true
		case a == "-f" && i+1 < len(args):
			from = args[i+1]
			i++
		case strings.HasPrefix(a, "-f") && len(a) > 2:
			from = a[2:]
		case a == "-F" || a == "-o" || a == "-B" || a == "-N" || a == "-R" || a == "-V":
			i++ // option with a value we don't use
		case strings.HasPrefix(a, "-"):
		default:
			to = append(to, a)
		}
	}
	data, err := io.ReadAll(r)
	if err != nil {
		return err
	}
	data = bytes.ReplaceAll(data, []byte("\r\n"), []byte("\n"))
	msg, err := mail.ReadMessage(bytes.NewReader(data))
	if err != nil {
		return fmt.Errorf("read message: %w", err)
	}
	if headers || len(to) == 0 {
		for _, h := range []string{"To", "Cc", "Bcc"} {
			if list, err := msg.Header.AddressList(h); err == nil {
				for _, a := range list {
					to = append(to, a.Address)
				}
			}
		}
	}
	if len(to) == 0 {
		return errors.New("no recipients")
	}
	if from == "" {
		if list, err := msg.Header.AddressList("From"); err == nil && len(list) > 0 {
			from = list[0].Address
		} else {
			from = "wordpress@localhost"
		}
	}
	// Bcc stays out of what the recipients see.
	data = dropHeader(data, "Bcc")
	return smtp.SendMail(addr, nil, from, to, bytes.ReplaceAll(data, []byte("\n"), []byte("\r\n")))
}

// dropHeader removes a header (and its folded lines) from the header block.
func dropHeader(data []byte, name string) []byte {
	head, body, found := bytes.Cut(data, []byte("\n\n"))
	if !found {
		return data
	}
	var out [][]byte
	skip := false
	for _, l := range bytes.Split(head, []byte("\n")) {
		if len(l) > 0 && (l[0] == ' ' || l[0] == '\t') {
			if !skip {
				out = append(out, l)
			}
			continue
		}
		k, _, _ := bytes.Cut(l, []byte(":"))
		skip = strings.EqualFold(strings.TrimSpace(string(k)), name)
		if !skip {
			out = append(out, l)
		}
	}
	return append(append(bytes.Join(out, []byte("\n")), '\n', '\n'), body...)
}
