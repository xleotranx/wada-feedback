package mail

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"sync"
	"testing"
	"time"

	"wada-feedback/internal/store"
)

type outboxMailer struct {
	mu        sync.Mutex
	messages  []Message
	failures  int
	failFirst int
}

func (m *outboxMailer) Send(_ context.Context, msg Message) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.messages = append(m.messages, msg)
	if len(m.messages) <= m.failFirst {
		m.failures++
		return errors.New("smtp down")
	}
	return nil
}

func (m *outboxMailer) count() int {
	m.mu.Lock()
	defer m.mu.Unlock()
	return len(m.messages)
}

func waitFor(t *testing.T, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		if cond() {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("condition not met before deadline")
}

func outboxDB(t *testing.T) *store.Store {
	t.Helper()
	st, err := store.Open(context.Background(), ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	return st
}

func TestOutboxDeliversAndDeletes(t *testing.T) {
	st := outboxDB(t)
	next := &outboxMailer{}
	o := newOutbox(st.DB, next, slog.New(slog.NewTextHandler(io.Discard, nil)), 10*time.Millisecond)
	defer o.Close()

	if err := o.Send(context.Background(), Message{To: "lan@example.com", Subject: "Hi", Body: "Body"}); err != nil {
		t.Fatal(err)
	}
	waitFor(t, func() bool { return next.count() == 1 })
	waitFor(t, func() bool {
		var n int
		_ = st.DB.QueryRow(`SELECT COUNT(*) FROM mail_outbox`).Scan(&n)
		return n == 0
	})
	if got := next.messages[0]; got.To != "lan@example.com" || got.Subject != "Hi" {
		t.Fatalf("delivered %+v", got)
	}
}

func TestOutboxDeliversQueuedRowsOnStart(t *testing.T) {
	st := outboxDB(t)
	if _, err := st.DB.Exec(`INSERT INTO mail_outbox (to_addr, subject, body) VALUES (?, ?, ?)`,
		"bao@example.com", "After restart", "Body"); err != nil {
		t.Fatal(err)
	}
	next := &outboxMailer{}
	o := newOutbox(st.DB, next, slog.New(slog.NewTextHandler(io.Discard, nil)), 10*time.Millisecond)
	defer o.Close()

	waitFor(t, func() bool { return next.count() == 1 })
	waitFor(t, func() bool {
		var n int
		_ = st.DB.QueryRow(`SELECT COUNT(*) FROM mail_outbox`).Scan(&n)
		return n == 0
	})
}

func TestOutboxRetriesThenSucceeds(t *testing.T) {
	st := outboxDB(t)
	next := &outboxMailer{failFirst: 2}
	o := newOutbox(st.DB, next, slog.New(slog.NewTextHandler(io.Discard, nil)), 10*time.Millisecond)
	defer o.Close()

	if err := o.Send(context.Background(), Message{To: "minh@example.com", Subject: "Retry", Body: "Body"}); err != nil {
		t.Fatal(err)
	}
	waitFor(t, func() bool { return next.count() == 3 })
	waitFor(t, func() bool {
		var n int
		_ = st.DB.QueryRow(`SELECT COUNT(*) FROM mail_outbox`).Scan(&n)
		return n == 0
	})
}

func TestOutboxKeepsFailedMail(t *testing.T) {
	st := outboxDB(t)
	next := &outboxMailer{failFirst: 1 << 30}
	o := newOutbox(st.DB, next, slog.New(slog.NewTextHandler(io.Discard, nil)), time.Millisecond)
	defer o.Close()

	if err := o.Send(context.Background(), Message{To: "stuck@example.com", Subject: "Stuck", Body: "Body"}); err != nil {
		t.Fatal(err)
	}
	waitFor(t, func() bool {
		n, _ := o.Failed(context.Background())
		return n == 1
	})
	var rows int
	if err := st.DB.QueryRow(`SELECT COUNT(*) FROM mail_outbox`).Scan(&rows); err != nil || rows != 1 {
		t.Fatalf("kept mail rows = %d, err = %v; want 1", rows, err)
	}
}

func TestOutboxRecentAndRetryNow(t *testing.T) {
	st := outboxDB(t)
	next := &outboxMailer{failFirst: 1}
	o := newOutbox(st.DB, next, slog.New(slog.NewTextHandler(io.Discard, nil)), time.Hour)
	defer o.Close()
	if err := o.Send(context.Background(), Message{To: "a@example.com", Subject: "Hi", Body: "secret body"}); err != nil {
		t.Fatal(err)
	}
	waitFor(t, func() bool { return len(o.Recent()) == 1 })
	q, err := o.Queue(context.Background(), 10)
	if err != nil || len(q) != 1 || q[0].Attempts != 1 || q[0].LastError == "" {
		t.Fatalf("queue = %+v err=%v", q, err)
	}
	if r := o.Recent()[0]; r.OK || r.To != "a@example.com" {
		t.Fatalf("recent = %+v", r)
	}
	n, err := o.RetryNow(context.Background())
	if err != nil || n != 1 {
		t.Fatalf("retry n=%d err=%v", n, err)
	}
	waitFor(t, func() bool { return len(o.Recent()) == 2 })
	if r := o.Recent()[0]; !r.OK || r.Attempt != 2 {
		t.Fatalf("newest = %+v", r)
	}
	if q, _ := o.Queue(context.Background(), 10); len(q) != 0 {
		t.Fatalf("queue after success = %+v", q)
	}
}
