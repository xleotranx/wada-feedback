package service_test

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"

	"wada-feedback/internal/httpapi"
	"wada-feedback/internal/service"
	"wada-feedback/internal/store"
)

func benchmarkService(b *testing.B, posts int) (*service.Service, http.Handler) {
	b.Helper()
	st, err := store.Open(context.Background(), ":memory:")
	if err != nil {
		b.Fatal(err)
	}
	b.Cleanup(func() { st.Close() })

	fm := &fakeMail{}
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	svc := service.New(st, fm, service.Options{
		BaseURL: "http://localhost:8080", SiteName: "Acme", AdminEmail: "boss@acme.com",
		SessionSecret: "test-secret-0123456789abcdef0123456789abcdef", UploadsDir: b.TempDir(),
	}, log)

	ctx := context.Background()
	intent, err := svc.RequestLink(ctx, "lan@example.com", "/", "en")
	if err != nil {
		b.Fatal(err)
	}
	fm.mu.Lock()
	body := fm.sent[len(fm.sent)-1].Body
	fm.mu.Unlock()
	m := linkRe.FindStringSubmatch(body)
	if len(m) < 2 {
		b.Fatal("no verify link in mail")
	}
	token, err := url.ParseQuery(m[1])
	if err != nil {
		b.Fatal(err)
	}
	_, lan, _, err := svc.VerifyLink(ctx, token.Get("token"), intent)
	if err != nil {
		b.Fatal(err)
	}

	// Direct inserts keep benchmark setup quick; the FTS triggers stay honest.
	for i := range posts {
		if _, err := st.DB.ExecContext(ctx,
			`INSERT INTO posts (author_id, title, body, vote_count) VALUES (?, ?, '', ?)`,
			lan.ID, fmt.Sprintf("Idea number %05d about exports and reports", i), i%17); err != nil {
			b.Fatal(err)
		}
	}
	return svc, httpapi.NewRouter(httpapi.Options{Service: svc, DB: st.DB, Log: log})
}

// The board's default sort is the hottest query. At 50k posts the pinned vote
// index is ~130x faster than the planner's merged_into_id scan + temp sort
// (38.8 ms -> 0.30 ms on the development machine).
func BenchmarkListPosts(b *testing.B) {
	svc, _ := benchmarkService(b, 2000)
	ctx := context.Background()
	b.ResetTimer()
	b.ReportAllocs()
	for range b.N {
		if _, err := svc.ListPosts(ctx, nil, service.ListInput{}); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkListPostsAtScale(b *testing.B) {
	if testing.Short() {
		b.Skip("50k-row setup")
	}
	svc, _ := benchmarkService(b, 50000)
	ctx := context.Background()
	b.ResetTimer()
	b.ReportAllocs()
	for range b.N {
		if _, err := svc.ListPosts(ctx, nil, service.ListInput{}); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkHTTPListPosts(b *testing.B) {
	_, router := benchmarkService(b, 2000)
	req := httptest.NewRequest(http.MethodGet, "/api/posts", nil)
	b.ResetTimer()
	b.ReportAllocs()
	for range b.N {
		w := httptest.NewRecorder()
		router.ServeHTTP(w, req)
		if w.Code != http.StatusOK {
			b.Fatalf("status %d: %s", w.Code, w.Body.String())
		}
	}
}

// Settings are read by the private-board gate on nearly every request. The
// snapshot cache makes this a map lookup instead of a SQLite round trip.
func BenchmarkIsPrivateBoard(b *testing.B) {
	svc, _ := benchmarkService(b, 0)
	ctx := context.Background()
	_ = svc.IsPrivateBoard(ctx) // warm the snapshot before timing
	b.ResetTimer()
	b.ReportAllocs()
	for range b.N {
		_ = svc.IsPrivateBoard(ctx)
	}
}
