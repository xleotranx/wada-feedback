package service_test

import (
	"bytes"
	"context"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
	"time"

	"wada-feedback/internal/httpapi"
	"wada-feedback/internal/service"
	"wada-feedback/internal/store"
)

func signInTestUser(b *testing.B, svc *service.Service, fm *fakeMail, email string) *service.User {
	b.Helper()
	ctx := context.Background()
	intent, err := svc.RequestLink(ctx, email, "/", "en")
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
	_, u, _, err := svc.VerifyLink(ctx, token.Get("token"), intent)
	if err != nil {
		b.Fatal(err)
	}
	return u
}

func benchmarkSetup(b *testing.B, posts int) (*service.Service, http.Handler, *store.Store, *service.User, *service.User) {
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

	boss := signInTestUser(b, svc, fm, "boss@acme.com")
	lan := signInTestUser(b, svc, fm, "lan@example.com")

	ctx := context.Background()
	// Direct inserts keep benchmark setup quick; the FTS triggers stay honest.
	for i := range posts {
		if _, err := st.DB.ExecContext(ctx,
			`INSERT INTO posts (author_id, title, body, vote_count) VALUES (?, ?, '', ?)`,
			lan.ID, fmt.Sprintf("Idea number %05d about exports and reports", i), i%17); err != nil {
			b.Fatal(err)
		}
	}
	return svc, httpapi.NewRouter(httpapi.Options{Service: svc, DB: st.DB, Log: log}), st, lan, boss
}

func benchmarkService(b *testing.B, posts int) (*service.Service, http.Handler) {
	b.Helper()
	svc, router, _, _, _ := benchmarkSetup(b, posts)
	return svc, router
}

func warmCacheFull(ctx context.Context, svc *service.Service) {
	// Fill the 256-slot cache so monotonically increasing cache keys miss cleanly.
	for i := range 260 {
		_, _ = svc.ListPosts(ctx, &service.User{ID: int64(10_000 + i)}, service.ListInput{})
	}
}

// The board's default sort is the hottest query. At 50k posts the pinned vote
// index is ~130x faster than the planner's merged_into_id scan + temp sort.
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

func BenchmarkListPostsColdAtScale(b *testing.B) {
	if testing.Short() {
		b.Skip("50k-row setup")
	}
	svc, _ := benchmarkService(b, 50000)
	ctx := context.Background()
	warmCacheFull(ctx, svc)
	b.ResetTimer()
	b.ReportAllocs()
	for i := range b.N {
		if _, err := svc.ListPosts(ctx, &service.User{ID: int64(100_000 + i)}, service.ListInput{}); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkTrendingAtScale(b *testing.B) {
	if testing.Short() {
		b.Skip("50k-row setup")
	}
	svc, _, st, lan, _ := benchmarkSetup(b, 50000)
	ctx := context.Background()
	for i := 1; i <= 500; i++ {
		_, _ = st.DB.ExecContext(ctx, `INSERT OR IGNORE INTO votes (post_id, user_id) VALUES (?, ?)`, i, lan.ID)
	}
	warmCacheFull(ctx, svc)
	b.ResetTimer()
	b.ReportAllocs()
	for i := range b.N {
		if _, err := svc.ListPosts(ctx, &service.User{ID: int64(200_000 + i)}, service.ListInput{Sort: "trending"}); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkListStatusesAtScale(b *testing.B) {
	if testing.Short() {
		b.Skip("50k-row setup")
	}
	svc, _ := benchmarkService(b, 50000)
	ctx := context.Background()
	b.ResetTimer()
	b.ReportAllocs()
	for range b.N {
		if _, err := svc.ListStatuses(ctx); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkRoadmapAtScale(b *testing.B) {
	if testing.Short() {
		b.Skip("50k-row setup")
	}
	svc, _, st, _, _ := benchmarkSetup(b, 50000)
	ctx := context.Background()
	_, _ = st.DB.ExecContext(ctx, `UPDATE posts SET status = CASE id % 3 WHEN 0 THEN 'planned' WHEN 1 THEN 'in_progress' ELSE 'done' END, status_key = CASE id % 3 WHEN 0 THEN 'planned' WHEN 1 THEN 'in_progress' ELSE 'done' END WHERE id <= 600`)
	warmCacheFull(ctx, svc)
	b.ResetTimer()
	b.ReportAllocs()
	for i := range b.N {
		if _, err := svc.Roadmap(ctx, &service.User{ID: int64(300_000 + i)}); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkTriageAtScale(b *testing.B) {
	if testing.Short() {
		b.Skip("50k-row setup")
	}
	svc, _, _, _, boss := benchmarkSetup(b, 50000)
	ctx := context.Background()
	now := time.Now().UTC()
	warmCacheFull(ctx, svc)
	b.ResetTimer()
	b.ReportAllocs()
	for i := range b.N {
		svc.Now = func() time.Time { return now.Add(time.Duration(i+1) * time.Second) }
		if _, err := svc.TriagePage(ctx, boss, service.TriageQuery{}); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkInsightsAtScale(b *testing.B) {
	if testing.Short() {
		b.Skip("50k-row setup")
	}
	svc, _, st, _, boss := benchmarkSetup(b, 50000)
	ctx := context.Background()
	for _, q := range []string{
		`INSERT INTO post_events (post_id, actor_id, kind, to_status, to_kind, created_at)
		 SELECT id, author_id, 'created', COALESCE(status_key, status), status, created_at FROM posts`,
		`INSERT INTO post_events (post_id, actor_id, kind, created_at)
		 SELECT id, author_id, 'response', created_at + 3600 FROM posts WHERE id % 5 = 0`,
		`INSERT INTO post_events (post_id, actor_id, kind, from_status, from_kind, to_status, to_kind, created_at)
		 SELECT id, author_id, 'status', COALESCE(status_key, status), status, 'done', 'done', created_at + 86400 FROM posts WHERE id % 10 = 0`,
	} {
		if _, err := st.DB.ExecContext(ctx, q); err != nil {
			b.Fatal(err)
		}
	}
	now := time.Now().UTC()
	warmCacheFull(ctx, svc)
	b.ResetTimer()
	b.ReportAllocs()
	for i := range b.N {
		svc.Now = func() time.Time { return now.Add(time.Duration(i+1) * time.Minute) }
		if _, err := svc.Insights(ctx, boss); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkChangelog(b *testing.B) {
	svc, _, st, _, _ := benchmarkSetup(b, 2000)
	ctx := context.Background()
	_, _ = st.DB.ExecContext(ctx, `UPDATE posts SET status = 'done', status_key = 'done', response = 'Shipped.', changelog_published_at = created_at WHERE id <= 100`)
	b.ResetTimer()
	b.ReportAllocs()
	for range b.N {
		if _, err := svc.Changelog(ctx); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkResizeImage(b *testing.B) {
	svc, _, _, lan, _ := benchmarkSetup(b, 0)
	img := image.NewNRGBA(image.Rect(0, 0, 1600, 1200))
	for y := 0; y < 1200; y++ {
		for x := 0; x < 1600; x++ {
			img.SetNRGBA(x, y, color.NRGBA{R: uint8(x), G: uint8(y), B: uint8(x ^ y), A: 255})
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		b.Fatal(err)
	}
	raw := buf.Bytes()
	ctx := context.Background()
	b.ResetTimer()
	b.ReportAllocs()
	for range b.N {
		att, err := svc.UploadAttachment(ctx, lan, "shot.png", raw)
		if err != nil {
			b.Fatal(err)
		}
		if err := svc.DeleteAttachment(ctx, lan, att.ID); err != nil {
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
