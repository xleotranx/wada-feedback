package webhook_test

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net/url"
	"strings"
	"testing"

	"wada-feedback/internal/webhook"
)

type urlErrSender struct{}

func (urlErrSender) Send(_ context.Context, targetURL, _ string, _ webhook.Event) error {
	return &url.Error{Op: "Post", URL: targetURL, Err: errors.New("connection refused")}
}

func TestAsyncRecentHidesURLPath(t *testing.T) {
	a := webhook.NewAsync(urlErrSender{}, slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err := a.Send(context.Background(), "https://hooks.slack.com/services/T0/B0/SECRET", "", webhook.Event{Type: "post.created"}); err != nil {
		t.Fatal(err)
	}
	a.Close()
	r := a.Recent()
	if len(r) != 1 || r[0].OK || r[0].Host != "hooks.slack.com" || r[0].Attempts != 3 {
		t.Fatalf("recent = %+v", r)
	}
	if strings.Contains(r[0].Error, "SECRET") || r[0].Error != "connection refused" {
		t.Fatalf("error leaks the URL: %q", r[0].Error)
	}
}
