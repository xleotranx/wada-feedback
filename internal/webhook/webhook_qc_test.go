package webhook_test

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"wada-feedback/internal/webhook"
)

func TestHTTPWebhookRejectsRedirects(t *testing.T) {
	var targetHit bool
	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		targetHit = true
		w.WriteHeader(http.StatusOK)
	}))
	defer target.Close()
	redirect := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, target.URL, http.StatusFound)
	}))
	defer redirect.Close()

	err := webhook.NewHTTP(true).Send(context.Background(), redirect.URL, "secret", webhook.Event{Type: "post.created"})
	if err == nil {
		t.Fatal("a redirect should fail delivery instead of being followed")
	}
	if targetHit {
		t.Fatal("webhook followed the redirect and sent the event to the new host")
	}
}

func TestHTTPWebhookRedactsURLCredentials(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	target := strings.Replace(srv.URL, "http://", "http://user:super-secret@", 1)
	srv.Close() // connection refused, so the error carries the URL

	err := webhook.NewHTTP(true).Send(context.Background(), target, "", webhook.Event{Type: "post.created"})
	if err == nil {
		t.Fatal("delivery to a closed server should fail")
	}
	if strings.Contains(err.Error(), "super-secret") {
		t.Fatalf("webhook URL credentials leaked into the error: %v", err)
	}
}

type panicOnceSender struct {
	mu    sync.Mutex
	calls int
}

func (p *panicOnceSender) Send(_ context.Context, _, _ string, _ webhook.Event) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.calls++
	if p.calls == 1 {
		panic("sender boom")
	}
	return nil
}

func TestAsyncWebhookSurvivesPanicAndClose(t *testing.T) {
	s := &panicOnceSender{}
	a := webhook.NewAsync(s, slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err := a.Send(context.Background(), "https://example.test/hook", "secret", webhook.Event{Type: "one"}); err != nil {
		t.Fatal(err)
	}
	if err := a.Send(context.Background(), "https://example.test/hook", "secret", webhook.Event{Type: "two"}); err != nil {
		t.Fatal(err)
	}
	a.Close()

	s.mu.Lock()
	calls := s.calls
	s.mu.Unlock()
	if calls != 2 {
		t.Fatalf("worker stopped after a panic: %d of 2 events delivered", calls)
	}

	// Closing twice and sending after shutdown must not panic.
	a.Close()
	if err := a.Send(context.Background(), "https://example.test/hook", "", webhook.Event{Type: "late"}); err == nil {
		t.Fatal("Send after Close should return an error")
	}
}

// Webhooks must not reach loopback/RFC1918/metadata addresses unless the
// self-hosted escape hatch is enabled.
func TestHTTPWebhookBlocksPrivateTargetsByDefault(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	defer srv.Close()

	err := webhook.NewHTTP().Send(context.Background(), srv.URL, "", webhook.Event{Type: "post.created"})
	if err == nil || !strings.Contains(err.Error(), "not allowed") {
		t.Fatalf("private target error = %v, want blocked", err)
	}
	if err := webhook.NewHTTP(true).Send(context.Background(), srv.URL, "", webhook.Event{Type: "post.created"}); err != nil {
		t.Fatalf("allowPrivate target: %v", err)
	}
}
