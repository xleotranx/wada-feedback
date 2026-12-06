package mail

import (
	"bufio"
	"context"
	"fmt"
	"net"
	"net/smtp"
	"strings"
	"testing"
)

func TestNewSMTPTLSModes(t *testing.T) {
	cases := []struct {
		raw       string
		addr      string
		implicit  bool
		plaintext bool
		wantErr   bool
	}{
		{"smtp://smtp.example.com?from=hello@example.com", "smtp.example.com:587", false, false, false},
		{"smtp://smtp.example.com:2525?from=hello@example.com", "smtp.example.com:2525", false, false, false},
		{"smtps://smtp.example.com?from=hello@example.com", "smtp.example.com:465", true, false, false},
		{"smtp://relay:2525?tls=off&from=hello@example.com", "relay:2525", false, true, false},
		{"smtps://smtp.example.com?tls=off&from=hello@example.com", "", false, false, true},
		{"http://smtp.example.com?from=hello@example.com", "", false, false, true},
		{"smtp://smtp.example.com?from=hello@example.com&tls=bogus", "", false, false, true},
	}
	for _, tc := range cases {
		s, err := NewSMTP(tc.raw)
		if tc.wantErr {
			if err == nil {
				t.Errorf("%s: expected an error", tc.raw)
			}
			continue
		}
		if err != nil {
			t.Errorf("%s: %v", tc.raw, err)
			continue
		}
		if s.addr != tc.addr || s.implicitTLS != tc.implicit || s.allowPlaintext != tc.plaintext {
			t.Errorf("%s: addr=%q implicit=%v plaintext=%v", tc.raw, s.addr, s.implicitTLS, s.allowPlaintext)
		}
	}
}

func TestImplicitTLSPlainAuth(t *testing.T) {
	a := &implicitTLSPlainAuth{host: "smtp.example.com", username: "user", password: "pass"}
	mech, resp, err := a.Start(&smtp.ServerInfo{Name: "smtp.example.com", TLS: false})
	if err != nil || mech != "PLAIN" || string(resp) != "\x00user\x00pass" {
		t.Fatalf("auth = %q %q %v", mech, resp, err)
	}
	if _, _, err := a.Start(&smtp.ServerInfo{Name: "evil.example.com"}); err == nil {
		t.Fatal("auth accepted a different server name")
	}
}

func TestSMTPRequiresSTARTTLS(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()

	go func() {
		conn, err := ln.Accept()
		if err != nil {
			return
		}
		defer conn.Close()
		r := bufio.NewReader(conn)
		fmt.Fprint(conn, "220 test ESMTP\r\n")
		for {
			line, err := r.ReadString('\n')
			if err != nil {
				return
			}
			switch {
			case strings.HasPrefix(line, "EHLO"):
				// No STARTTLS in the extension list.
				fmt.Fprint(conn, "250-test\r\n250 OK\r\n")
			case strings.HasPrefix(line, "QUIT"):
				fmt.Fprint(conn, "221 bye\r\n")
				return
			default:
				fmt.Fprint(conn, "502 no\r\n")
			}
		}
	}()

	s, err := NewSMTP("smtp://" + ln.Addr().String() + "?from=hello@example.com")
	if err != nil {
		t.Fatal(err)
	}
	err = s.Send(context.Background(), Message{To: "lan@example.com", Subject: "hi"})
	if err == nil || !strings.Contains(err.Error(), "STARTTLS") {
		t.Fatalf("plaintext relay was not rejected: %v", err)
	}
}
