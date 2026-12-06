package service

import (
	"context"
	"io"
	"log/slog"
	"testing"
	"time"

	"wada-feedback/internal/store"
)

// An embed token is a short-lived session: using it must not slide it out to
// the normal 30-day cookie lifetime.
func TestEmbedSessionIsNotExtended(t *testing.T) {
	ctx := context.Background()
	st, err := store.Open(ctx, ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()

	svc := New(st, nil, Options{SessionSecret: "test-secret-0123456789abcdef0123456789abcdef"},
		slog.New(slog.NewTextHandler(io.Discard, nil)))
	now := time.Unix(1_800_000_000, 0)
	svc.Now = func() time.Time { return now }

	if _, err := st.DB.ExecContext(ctx, `INSERT INTO users (id, email) VALUES (1, 'lan@example.com')`); err != nil {
		t.Fatal(err)
	}
	u := &User{ID: 1, Email: "lan@example.com"}

	token, expires, err := svc.CreateEmbedSession(ctx, u)
	if err != nil {
		t.Fatal(err)
	}
	if want := now.Add(EmbedSessionTTL); !expires.Equal(want) {
		t.Fatalf("expires = %v, want %v", expires, want)
	}

	now = now.Add(time.Hour) // well inside the refresh window of a cookie session
	got, err := svc.EmbedSessionUser(ctx, token)
	if err != nil || got == nil || got.ID != u.ID {
		t.Fatalf("EmbedSessionUser = %+v, err = %v", got, err)
	}

	var expiresAt int64
	if err := st.DB.QueryRowContext(ctx, `SELECT expires_at FROM sessions`).Scan(&expiresAt); err != nil {
		t.Fatal(err)
	}
	if expiresAt != expires.Unix() {
		t.Fatalf("embed session extended: %d -> %d", expires.Unix(), expiresAt)
	}
}
