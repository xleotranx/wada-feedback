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

type Message struct {
	To      string
	Subject string
	Body    string
}

// Mailer is the only interface in the app: it lets tests and dev swap delivery.
type Mailer interface {
	Send(ctx context.Context, m Message) error
}

// Console prints emails to the log. Used in dev and when SMTP_URL is empty.
type Console struct{ Log *slog.Logger }

func (c Console) Send(_ context.Context, m Message) error {
	c.Log.Info("email (console mailer)", "to", m.To, "subject", m.Subject)
	fmt.Printf("\n──── email to %s ────\nSubject: %s\n\n%s\n────────────────────\n\n", m.To, m.Subject, m.Body)
	return nil
}

// SMTP sends through an SMTP server described by a URL. smtp:// requires
// STARTTLS; smtps:// uses implicit TLS (port 465). ?tls=off allows plaintext
// only for a trusted local relay.
//
//	smtp://user:pass@smtp.example.com:587?from=Acme%20Feedback%20<hello@acme.com>
type SMTP struct {
	addr           string
	host           string
	auth           smtp.Auth
	from           string
	implicitTLS    bool
	allowPlaintext bool
}

func NewSMTP(rawURL string) (*SMTP, error) {
	u, err := url.Parse(rawURL)
	if err != nil {
		// url.Parse echoes the raw URL, including any password, so do not wrap it.
		return nil, errors.New("parse SMTP_URL: invalid URL")
	}
	host := u.Hostname()
	if host == "" {
		return nil, errors.New("SMTP_URL needs a host")
	}
	port := u.Port()
	from := u.Query().Get("from")
	if from == "" {
		return nil, fmt.Errorf("SMTP_URL needs a ?from= address")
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
			// net/smtp's PlainAuth checks an internal TLS flag that is only set
			// by StartTLS, so it refuses auth on an already-TLS connection.
			// This auth is used only on the implicit-TLS path.
			s.auth = &implicitTLSPlainAuth{host: host, username: u.User.Username(), password: pass}
		} else {
			s.auth = smtp.PlainAuth("", u.User.Username(), pass, host)
		}
	}
	return s, nil
}

type implicitTLSPlainAuth struct {
	host     string
	username string
	password string
}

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

func (s *SMTP) tlsConfig() *tls.Config {
	return &tls.Config{ServerName: s.host, MinVersion: tls.VersionTLS12}
}

func (s *SMTP) Send(ctx context.Context, m Message) error {
	from, err := mail.ParseAddress(s.from)
	if err != nil {
		return fmt.Errorf("parse sender: %w", err)
	}
	to, err := mail.ParseAddress(m.To)
	if err != nil {
		return fmt.Errorf("parse recipient: %w", err)
	}
	data := formatMessage(from, to, m)

	var d net.Dialer
	var conn net.Conn
	if s.implicitTLS {
		td := &tls.Dialer{NetDialer: &d, Config: s.tlsConfig()}
		conn, err = td.DialContext(ctx, "tcp", s.addr)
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
	if _, err := w.Write([]byte(data)); err != nil {
		return err
	}
	if err := w.Close(); err != nil {
		return err
	}
	return c.Quit()
}

// formatMessage builds the RFC 5322 message. Address.String and
// mime.QEncoding handle non-ASCII display names and subjects; every header
// value is still stripped of CR/LF so a caller can never inject headers.
func formatMessage(from, to *mail.Address, m Message) string {
	var b strings.Builder
	fmt.Fprintf(&b, "From: %s\r\n", addressHeader(from))
	fmt.Fprintf(&b, "To: %s\r\n", addressHeader(to))
	fmt.Fprintf(&b, "Subject: %s\r\n", mime.QEncoding.Encode("UTF-8", sanitizeHeader(m.Subject)))
	fmt.Fprintf(&b, "Date: %s\r\n", time.Now().Format(time.RFC1123Z))
	b.WriteString("MIME-Version: 1.0\r\n" +
		"Content-Type: text/plain; charset=UTF-8\r\n" +
		"Content-Transfer-Encoding: quoted-printable\r\n\r\n")
	b.WriteString(quotedPrintableBody(m.Body))
	return b.String()
}

func addressHeader(a *mail.Address) string {
	if a.Name == "" {
		return sanitizeHeader(a.Address)
	}
	return sanitizeHeader(a.String())
}

// quotedPrintableBody keeps the message 7-bit safe and under SMTP's line
// length limit, and strips bare CR so it cannot be used for SMTP smuggling.
func quotedPrintableBody(body string) string {
	body = strings.ReplaceAll(body, "\r\n", "\n")
	body = strings.ReplaceAll(body, "\r", "")
	var b strings.Builder
	w := quotedprintable.NewWriter(&b)
	_, _ = w.Write([]byte(body))
	_ = w.Close()
	return b.String()
}

func sanitizeHeader(s string) string {
	return strings.NewReplacer("\r", " ", "\n", " ").Replace(s)
}
