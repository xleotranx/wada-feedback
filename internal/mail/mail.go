// Package mail sends plain-text emails. SMTP in prod, console in dev.
package mail

import (
	"context"
	"crypto/tls"
	"fmt"
	"log/slog"
	"net"
	"net/mail"
	"net/smtp"
	"net/url"
	"strings"
	"sync"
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

// SMTP sends through an SMTP server described by a URL:
//
//	smtp://user:pass@smtp.example.com:587?from=Acme%20Feedback%20<hello@acme.com>
type SMTP struct {
	addr string
	host string
	auth smtp.Auth
	from string
}

func NewSMTP(rawURL string) (*SMTP, error) {
	u, err := url.Parse(rawURL)
	if err != nil {
		return nil, fmt.Errorf("parse SMTP_URL: %w", err)
	}
	host := u.Hostname()
	port := u.Port()
	if port == "" {
		port = "587"
	}
	from := u.Query().Get("from")
	if from == "" {
		return nil, fmt.Errorf("SMTP_URL needs a ?from= address")
	}
	if _, err := mail.ParseAddress(from); err != nil {
		return nil, fmt.Errorf("SMTP_URL from: %w", err)
	}
	s := &SMTP{addr: net.JoinHostPort(host, port), host: host, from: from}
	if u.User != nil {
		pass, _ := u.User.Password()
		s.auth = smtp.PlainAuth("", u.User.Username(), pass, host)
	}
	return s, nil
}

func (s *SMTP) Send(ctx context.Context, m Message) error {
	fromAddr, _ := mail.ParseAddress(s.from)
	var b strings.Builder
	fmt.Fprintf(&b, "From: %s\r\n", s.from)
	fmt.Fprintf(&b, "To: %s\r\n", m.To)
	fmt.Fprintf(&b, "Subject: %s\r\n", sanitizeHeader(m.Subject))
	fmt.Fprintf(&b, "Date: %s\r\n", time.Now().Format(time.RFC1123Z))
	b.WriteString("MIME-Version: 1.0\r\nContent-Type: text/plain; charset=UTF-8\r\n\r\n")
	b.WriteString(strings.ReplaceAll(m.Body, "\n", "\r\n"))

	var d net.Dialer
	conn, err := d.DialContext(ctx, "tcp", s.addr)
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

	if ok, _ := c.Extension("STARTTLS"); ok {
		if err := c.StartTLS(&tls.Config{ServerName: s.host, MinVersion: tls.VersionTLS12}); err != nil {
			return err
		}
	}
	if s.auth != nil {
		if err := c.Auth(s.auth); err != nil {
			return err
		}
	}
	if err := c.Mail(fromAddr.Address); err != nil {
		return err
	}
	if err := c.Rcpt(m.To); err != nil {
		return err
	}
	w, err := c.Data()
	if err != nil {
		return err
	}
	if _, err := w.Write([]byte(b.String())); err != nil {
		return err
	}
	if err := w.Close(); err != nil {
		return err
	}
	return c.Quit()
}

func sanitizeHeader(s string) string {
	return strings.NewReplacer("\r", " ", "\n", " ").Replace(s)
}

// Async wraps a Mailer with a small buffered channel and one worker goroutine.
// No queue infra: failures are logged and dropped. Fine at this scale.
type Async struct {
	next Mailer
	log  *slog.Logger
	ch   chan Message
	wg   sync.WaitGroup
}

func NewAsync(next Mailer, log *slog.Logger) *Async {
	a := &Async{next: next, log: log, ch: make(chan Message, 256)}
	a.wg.Add(1)
	go a.run()
	return a
}

func (a *Async) run() {
	defer a.wg.Done()
	for m := range a.ch {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		if err := a.next.Send(ctx, m); err != nil {
			a.log.Error("send email", "to", m.To, "subject", m.Subject, "err", err)
		}
		cancel()
	}
}

// Direct returns the wrapped mailer for callers that must observe delivery
// errors instead of having them logged in the background.
func (a *Async) Direct() Mailer { return a.next }

// Send enqueues the message. It never blocks: if the buffer is full the email is dropped.
func (a *Async) Send(_ context.Context, m Message) error {
	select {
	case a.ch <- m:
		return nil
	default:
		a.log.Warn("email queue full, dropping", "to", m.To)
		return fmt.Errorf("mail queue full")
	}
}

// Close drains pending emails. Call once on shutdown.
func (a *Async) Close() {
	close(a.ch)
	a.wg.Wait()
}
