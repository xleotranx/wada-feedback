// Package mail sends plain-text emails. SMTP in prod, console in dev.
package mail

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"log/slog"
	"mime"
	"mime/quotedprintable"
	"net"
	"net/mail"
	"net/smtp"
	"net/url"
	"strings"
	"time"
)

type Message struct{ To, Subject, Body string }
type Mailer interface{ Send(ctx context.Context, m Message) error }
type Console struct{ Log *slog.Logger }

func (c Console) Send(_ context.Context, m Message) error {
	c.Log.Info("email (console mailer)", "to", m.To, "subject", m.Subject)
	fmt.Printf("\n──── email to %s ────\nSubject: %s\n\n%s\n────────────────────\n\n", m.To, m.Subject, m.Body)
	return nil
}

type SMTP struct {
	addr, host, from            string
	auth                        smtp.Auth
	implicitTLS, allowPlaintext bool
}

func NewSMTP(rawURL string) (*SMTP, error) {
	u, err := url.Parse(rawURL)
	if err != nil {
		return nil, errors.New("parse SMTP_URL: invalid URL")
	}
	host, port, from := u.Hostname(), u.Port(), u.Query().Get("from")
	if host == "" {
		return nil, errors.New("SMTP_URL needs a host")
	}
	if from == "" {
		return nil, errors.New("SMTP_URL needs a ?from= address")
	}
	if _, err := mail.ParseAddress(from); err != nil {
		return nil, fmt.Errorf("SMTP_URL from: %w", err)
	}
	s := &SMTP{host: host, from: from}
	switch u.Scheme {
	case "smtp":
		if port == "" {
			port = "587"
		}
	case "smtps":
		if port == "" {
			port = "465"
		}
		s.implicitTLS = true
	default:
		return nil, errors.New("SMTP_URL must start with smtp:// or smtps://")
	}
	switch u.Query().Get("tls") {
	case "":
	case "off":
		if s.implicitTLS {
			return nil, errors.New("SMTP_URL: ?tls=off cannot be used with smtps://")
		}
		s.allowPlaintext = true
	default:
		return nil, errors.New(`SMTP_URL: tls must be "off" or omitted`)
	}
	s.addr = net.JoinHostPort(host, port)
	if u.User != nil {
		pass, _ := u.User.Password()
		if s.implicitTLS {
			s.auth = &implicitTLSPlainAuth{host: host, username: u.User.Username(), password: pass}
		} else {
			s.auth = smtp.PlainAuth("", u.User.Username(), pass, host)
		}
	}
	return s, nil
}

type implicitTLSPlainAuth struct{ host, username, password string }

func (a *implicitTLSPlainAuth) Start(server *smtp.ServerInfo) (string, []byte, error) {
	if server.Name != a.host {
		return "", nil, errors.New("wrong host name")
	}
	return "PLAIN", []byte("\x00" + a.username + "\x00" + a.password), nil
}
func (a *implicitTLSPlainAuth) Next(_ []byte, more bool) ([]byte, error) {
	if more {
		return nil, errors.New("unexpected server challenge")
	}
	return nil, nil
}
func (s *SMTP) tlsConfig() *tls.Config { return &tls.Config{ServerName: s.host, MinVersion: tls.VersionTLS12} }

func (s *SMTP) Send(ctx context.Context, m Message) error {
	from, err := mail.ParseAddress(s.from)
	if err != nil {
		return fmt.Errorf("parse sender: %w", err)
	}
	to, err := mail.ParseAddress(m.To)
	if err != nil {
		return fmt.Errorf("parse recipient: %w", err)
	}
	var d net.Dialer
	var conn net.Conn
	if s.implicitTLS {
		conn, err = (&tls.Dialer{NetDialer: &d, Config: s.tlsConfig()}).DialContext(ctx, "tcp", s.addr)
	} else {
		conn, err = d.DialContext(ctx, "tcp", s.addr)
	}
	if err != nil {
		return err
	}
	if deadline, ok := ctx.Deadline(); ok {
		_ = conn.SetDeadline(deadline)
	}
	c, err := smtp.NewClient(conn, s.host)
	if err != nil {
		_ = conn.Close()
		return err
	}
	defer c.Close()
	if !s.implicitTLS {
		ok, _ := c.Extension("STARTTLS")
		if !ok && !s.allowPlaintext {
			return errors.New("SMTP server does not offer STARTTLS; use smtps:// or add ?tls=off only for a trusted local relay")
		}
		if ok {
			if err := c.StartTLS(s.tlsConfig()); err != nil {
				return err
			}
		}
	}
	if s.auth != nil {
		if err := c.Auth(s.auth); err != nil {
			return err
		}
	}
	if err := c.Mail(from.Address); err != nil {
		return err
	}
	if err := c.Rcpt(to.Address); err != nil {
		return err
	}
	w, err := c.Data()
	if err != nil {
		return err
	}
	if _, err := w.Write([]byte(formatMessage(from, to, m))); err != nil {
		return err
	}
	if err := w.Close(); err != nil {
		return err
	}
	return c.Quit()
}

func formatMessage(from, to *mail.Address, m Message) string {
	var b strings.Builder
	fmt.Fprintf(&b, "From: %s\r\nTo: %s\r\nSubject: %s\r\nDate: %s\r\n",
		addressHeader(from), addressHeader(to), mime.QEncoding.Encode("UTF-8", sanitizeHeader(m.Subject)), time.Now().Format(time.RFC1123Z))
	b.WriteString("MIME-Version: 1.0\r\nContent-Type: text/plain; charset=UTF-8\r\nContent-Transfer-Encoding: quoted-printable\r\n\r\n")
	b.WriteString(quotedPrintableBody(m.Body))
	return b.String()
}

func addressHeader(a *mail.Address) string {
	if a.Name == "" {
		return sanitizeHeader(a.Address)
	}
	return sanitizeHeader(a.String())
}

func quotedPrintableBody(body string) string {
	body = strings.ReplaceAll(strings.ReplaceAll(body, "\r\n", "\n"), "\r", "")
	var b strings.Builder
	w := quotedprintable.NewWriter(&b)
	_, _ = w.Write([]byte(body))
	_ = w.Close()
	return b.String()
}

func sanitizeHeader(s string) string { return strings.NewReplacer("\r", " ", "\n", " ").Replace(s) }
