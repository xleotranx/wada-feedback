package mail

import (
	"context"
	"io"
	"log/slog"
	"mime/quotedprintable"
	"net/mail"
	"strings"
	"sync"
	"testing"
)

func TestFormatMessageCannotInjectHeaders(t *testing.T) {
	from := &mail.Address{Name: "Acme Feedback", Address: "hello@example.com"}
	to := &mail.Address{Name: `Lan "Ops"`, Address: "lan@example.com"}
	body := "Xin chào\r\nsecond line\rwith a bare CR\n" + strings.Repeat("long line ", 200)

	data := formatMessage(from, to, Message{
		To:      to.String(),
		Subject: "Cập nhật\r\nBcc: evil@example.com",
		Body:    body,
	})

	// The whole message must still parse: an injected CRLF would corrupt the
	// header block and the subject would no longer be a single encoded field.
	if _, err := mail.ReadMessage(strings.NewReader(data)); err != nil {
		t.Fatalf("formatMessage produced an unparseable message: %v\n%s", err, data)
	}
	head, encodedBody, ok := strings.Cut(data, "\r\n\r\n")
	if !ok {
		t.Fatal("missing header/body separator")
	}
	if strings.Contains(head, "\r\nBcc:") || strings.Contains(head, "\r\nTo: evil") {
		t.Fatalf("header injection survived: %s", head)
	}
	if !strings.Contains(head, "Subject: =?UTF-8?q?") {
		t.Fatalf("non-ASCII subject was not encoded: %s", head)
	}
	if !strings.Contains(head, "Content-Transfer-Encoding: quoted-printable") {
		t.Fatalf("body is not declared quoted-printable: %s", head)
	}

	decoded, err := io.ReadAll(quotedprintable.NewReader(strings.NewReader(encodedBody)))
	if err != nil {
		t.Fatalf("decode body: %v", err)
	}
	want := strings.ReplaceAll(body, "\r\n", "\n")
	want = strings.ReplaceAll(want, "\r", "")
	if got := strings.ReplaceAll(string(decoded), "\r\n", "\n"); got != want {
		t.Fatalf("body changed in transit:\ngot  %q\nwant %q", got, want)
	}
	for _, line := range strings.Split(encodedBody, "\r\n") {
		if len(line) > 998 {
			t.Fatalf("line too long for SMTP: %d bytes", len(line))
		}
	}
}

func TestSendRejectsCRLFRecipient(t *testing.T) {
	s := &SMTP{from: "Acme Feedback <hello@example.com>"}
	err := s.Send(context.Background(), Message{
		To:      "victim@example.com\r\nBcc: evil@example.com",
		Subject: "hi",
	})
	if err == nil {
		t.Fatal("CRLF in the recipient must be rejected before dialing")
	}
}

func TestNewSMTPDoesNotLeakPasswordInParseError(t *testing.T) {
	_, err := NewSMTP("smtp://user:super-secret@%zz")
	if err == nil {
		t.Fatal("invalid SMTP_URL should fail")
	}
	if strings.Contains(err.Error(), "super-secret") {
		t.Fatalf("SMTP password leaked into the error: %v", err)
	}
}

type panicOnceMailer struct {
	mu    sync.Mutex
	calls int
}

func (p *panicOnceMailer) Send(_ context.Context, _ Message) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.calls++
	if p.calls == 1 {
		panic("mailer boom")
	}
	return nil
}

func TestAsyncSurvivesPanicAndClose(t *testing.T) {
	m := &panicOnceMailer{}
	a := NewAsync(m, slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err := a.Send(context.Background(), Message{To: "one@example.com"}); err != nil {
		t.Fatal(err)
	}
	if err := a.Send(context.Background(), Message{To: "two@example.com"}); err != nil {
		t.Fatal(err)
	}
	a.Close()

	m.mu.Lock()
	calls := m.calls
	m.mu.Unlock()
	if calls != 2 {
		t.Fatalf("worker stopped after a panic: %d of 2 messages delivered", calls)
	}

	// Closing twice and sending after shutdown must not panic.
	a.Close()
	if err := a.Send(context.Background(), Message{To: "late@example.com"}); err == nil {
		t.Fatal("Send after Close should return an error")
	}
}
