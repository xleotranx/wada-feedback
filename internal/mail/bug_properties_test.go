package mail

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"math/rand/v2"
	"strings"
	"testing"
	"time"

	"wada-feedback/internal/store"
)

// Commits 95af229 & 7dd69b4: durable mail outbox retries/backoff and SMTP TLS policy.
func TestBugProp_95af229_7dd69b4_OutboxAndTLSPolicy(t *testing.T) {
	rng := rand.New(rand.NewPCG(0x95af229, 0x7dd69b4))

	// Property 1: SMTP URL policy rejects invalid schemes, missing from, or smtps+?tls=off.
	badURLs := []string{
		"", "http://mx.example.com?from=a@b.com", "smtp://?from=a@b.com",
		"smtp://mx.example.com", "smtp://mx.example.com?from=bad-addr",
		"smtps://mx.example.com?from=a@b.com&tls=off", "smtp://mx.example.com?from=a@b.com&tls=bogus",
	}
	for _, u := range badURLs {
		if _, err := NewSMTP(u); err == nil {
			t.Fatalf("NewSMTP(%q) unexpectedly succeeded", u)
		}
	}
	for _, good := range []string{
		"smtp://mx.example.com?from=a@b.com",
		"smtps://mx.example.com:465?from=a@b.com",
		"smtp://user:pass@localhost:1025?from=a@b.com&tls=off",
	} {
		if _, err := NewSMTP(good); err != nil {
			t.Fatalf("NewSMTP(%q) failed: %v", good, err)
		}
	}

	// Property 2: Outbox persists messages across retries, caps exponential backoff, and deletes on success.
	st, err := store.Open(context.Background(), ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	inner := &outboxMailer{failFirst: 2}
	ob := newOutbox(st.DB, inner, slog.New(slog.NewTextHandler(io.Discard, nil)), 15*time.Millisecond)
	defer ob.Close()

	n := 3 + rng.IntN(4)
	msgs := make([]Message, n)
	for i := range msgs {
		msgs[i] = Message{To: "u@example.com", Subject: "Sub", Body: strings.Repeat("x", 10+rng.IntN(20))}
	}
	if err := ob.SendBatch(context.Background(), msgs); err != nil {
		t.Fatal(err)
	}
	waitFor(t, func() bool {
		q, _ := ob.Queue(context.Background(), 20)
		return len(q) == 0 && inner.count() >= n+2
	})

	// Property 3: Failed() counts entries hitting outboxMaxTries.
	if _, err := st.DB.Exec(`INSERT INTO mail_outbox (to_addr, subject, body, attempts, next_attempt_at) VALUES ('dead@example.com', 's', 'b', ?, ?)`,
		outboxMaxTries, time.Now().Add(time.Hour).Unix()); err != nil {
		t.Fatal(err)
	}
	failed, err := ob.Failed(context.Background())
	if err != nil || failed != 1 {
		t.Fatalf("Failed() = %d, err=%v, want 1", failed, err)
	}
	if _, err := ob.RetryNow(context.Background()); err != nil && !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
}
