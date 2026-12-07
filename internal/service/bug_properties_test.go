package service_test

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"io"
	"log/slog"
	"math/rand/v2"
	"net/url"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"wada-feedback/internal/service"
	"wada-feedback/internal/store"
)

func propSetup(t *testing.T, opts ...func(*service.Options)) (*service.Service, *store.Store, *fakeMail, *service.User) {
	t.Helper()
	st, err := store.Open(context.Background(), ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	fm := &fakeMail{}
	o := service.Options{
		BaseURL: "http://localhost:8080", SiteName: "Acme", AdminEmail: "boss@acme.com",
		SessionSecret: "test-secret-0123456789abcdef0123456789abcdef", UploadsDir: t.TempDir(),
	}
	for _, fn := range opts {
		fn(&o)
	}
	svc := service.New(st, fm, o, slog.New(slog.NewTextHandler(io.Discard, nil)))
	boss := propSignIn(t, svc, fm, "boss@acme.com")
	return svc, st, fm, boss
}

func propSignIn(t *testing.T, svc *service.Service, fm *fakeMail, email string) *service.User {
	t.Helper()
	ctx := context.Background()
	intent, err := svc.RequestLink(ctx, email, "/", "en")
	if err != nil {
		t.Fatal(err)
	}
	m := linkRe.FindStringSubmatch(fm.lastBody(t))
	q, _ := url.ParseQuery(m[1])
	_, u, _, err := svc.VerifyLink(ctx, q.Get("token"), intent)
	if err != nil {
		t.Fatal(err)
	}
	return u
}

func (f *fakeMail) lastBody(t *testing.T) string {
	t.Helper()
	f.mu.Lock()
	defer f.mu.Unlock()
	if len(f.sent) == 0 {
		t.Fatal("expected email")
	}
	return f.sent[len(f.sent)-1].Body
}

func samplePNG(w, h int, seed uint64) []byte {
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	rng := rand.New(rand.NewPCG(seed, seed^0x9e3779b9))
	for y := range h {
		for x := range w {
			img.SetNRGBA(x, y, color.NRGBA{R: uint8(rng.Uint32()), G: uint8(rng.Uint32()), B: uint8(rng.Uint32()), A: 255})
		}
	}
	var buf bytes.Buffer
	_ = png.Encode(&buf, img)
	return buf.Bytes()
}

// Commit e3f5760: fix: smoother first-use flows on the board, header and changelog.
func TestBugProp_e3f5760_FirstUseAndChangelogFlow(t *testing.T) {
	svc, _, fm, boss := propSetup(t)
	ctx := context.Background()
	rng := rand.New(rand.NewPCG(0xe3f5760, 1))
	u := propSignIn(t, svc, fm, "first@example.com")

	p, err := svc.CreatePost(ctx, u, service.CreatePostInput{Title: "First use onboarding flow", Body: "Make onboarding clear"})
	if err != nil {
		t.Fatal(err)
	}
	for i := range 20 {
		publish := rng.IntN(2) == 1
		resp := fmt.Sprintf("Shipped iteration %d", i)
		updated, _, err := svc.UpdateStatus(ctx, boss, p.ID, service.StatusUpdate{
			Status: service.StatusDone, Response: resp,
		})
		if err != nil {
			t.Fatal(err)
		}
		updated, err = svc.SetChangelogPublished(ctx, boss, p.ID, publish)
		if err != nil {
			t.Fatal(err)
		}
		if (updated.ChangelogPublishedAt != nil) != publish {
			t.Fatalf("publish=%v but ChangelogPublishedAt=%v", publish, updated.ChangelogPublishedAt)
		}
		cl, err := svc.Changelog(ctx)
		if err != nil {
			t.Fatal(err)
		}
		found := slices.ContainsFunc(cl.Posts, func(x service.Post) bool { return x.ID == p.ID })
		if found != publish {
			t.Fatalf("changelog contains post=%v, want %v", found, publish)
		}
	}
}

// Commit 7dd69b4: fix: close the audit findings and add embed sign-in.
func TestBugProp_7dd69b4_AuditAndEmbedSession(t *testing.T) {
	svc, _, fm, _ := propSetup(t)
	ctx := context.Background()
	now := time.Unix(1_700_000_000, 0).UTC()
	svc.Now = func() time.Time { return now }
	u := propSignIn(t, svc, fm, "embed@example.com")

	rng := rand.New(rand.NewPCG(0x7dd69b4, 2))
	for range 15 {
		tok, exp, err := svc.CreateEmbedSession(ctx, u)
		if err != nil {
			t.Fatal(err)
		}
		// Advance within cookie refresh window: embed session expiry must never extend.
		step := time.Duration(rng.IntN(int(service.EmbedSessionTTL/time.Minute)-1)) * time.Minute
		now = now.Add(step)
		got, err := svc.EmbedSessionUser(ctx, tok)
		if err != nil || got == nil || got.ID != u.ID {
			t.Fatalf("valid embed token rejected at +%v: %v", step, err)
		}
		remaining := exp.Sub(now)
		now = now.Add(remaining + time.Second)
		got, err = svc.EmbedSessionUser(ctx, tok)
		if err != nil || got != nil {
			t.Fatalf("expired embed token survived expiry (+%v): got=%+v err=%v", remaining, got, err)
		}
	}
}

// Commit eb226d8: fix: reject stale admin settings saves.
func TestBugProp_eb226d8_StaleAdminSettingsConflict(t *testing.T) {
	svc, _, _, boss := propSetup(t)
	ctx := context.Background()
	rng := rand.New(rand.NewPCG(0xeb226d8, 3))

	for i := range 25 {
		cur, err := svc.GetAdminSettings(ctx, boss)
		if err != nil {
			t.Fatal(err)
		}
		staleVer := cur.Version
		name := fmt.Sprintf("Acme %d", i)
		if _, err := svc.UpdateAdminSettings(ctx, boss, service.UpdateSettingsInput{
			SiteName: &name, Version: staleVer,
		}); err != nil {
			t.Fatalf("fresh save failed: %v", err)
		}
		// Any stale or fabricated mismatched version must return ErrSettingsChanged (409).
		badVer := staleVer
		if rng.IntN(2) == 1 {
			badVer = fmt.Sprintf("bogus-%d", rng.IntN(1000))
		}
		staleName := "Stale Overwrite"
		if _, err := svc.UpdateAdminSettings(ctx, boss, service.UpdateSettingsInput{
			SiteName: &staleName, Version: badVer,
		}); !errors.Is(err, service.ErrSettingsChanged) {
			t.Fatalf("stale save with version %q expected ErrSettingsChanged, got %v", badVer, err)
		}
	}
}

// Commit 95af229: fix: add durable mail outbox, TLS policy, and storage guards.
func TestBugProp_95af229_StorageQuotaAndOptimisticLocks(t *testing.T) {
	raw := samplePNG(64, 64, 95)
	quota := int64(len(raw)) * 3 // 90% ceiling < 3*len(raw), allows 1-2 uploads before rejecting
	svc, _, fm, boss := propSetup(t, func(o *service.Options) { o.StorageQuotaBytes = quota })
	ctx := context.Background()
	u := propSignIn(t, svc, fm, "quota@example.com")

	var uploaded int64
	for range 6 {
		att, err := svc.UploadAttachment(ctx, u, "tiny.png", raw)
		if err != nil {
			var se *service.Error
			if !errors.As(err, &se) || se.Code != "storage_full" {
				t.Fatalf("unexpected quota error: %v", err)
			}
			if uploaded+int64(len(raw))/2 > quota*9/10 {
				break
			}
		} else {
			uploaded += att.Size
			if uploaded > quota*9/10 {
				t.Fatalf("exceeded 90%% quota: uploaded=%d limit=%d", uploaded, quota*9/10)
			}
		}
	}

	// ExpectedUpdatedAt optimistic locking property across random status edits.
	p, err := svc.CreatePost(ctx, u, service.CreatePostInput{Title: "Optimistic locking on post updates"})
	if err != nil {
		t.Fatal(err)
	}
	for i := range 10 {
		stale := p.UpdatedAt.Unix()
		p, _, err = svc.UpdateStatus(ctx, boss, p.ID, service.StatusUpdate{
			Status: service.StatusPlanned, Response: fmt.Sprintf("Plan %d", i), ExpectedUpdatedAt: stale,
		})
		if err != nil {
			t.Fatalf("step %d fresh update failed: %v", i, err)
		}
		if _, _, err = svc.UpdateStatus(ctx, boss, p.ID, service.StatusUpdate{
			Status: service.StatusInProgress, Response: "Stale", ExpectedUpdatedAt: stale,
		}); !errors.Is(err, service.ErrPostChanged) {
			t.Fatalf("expected ErrPostChanged for stale timestamp %d, got %v", stale, err)
		}
	}
}

// Commit 846c64f: fix: resolve QC audit findings across auth, data, and UI.
func TestBugProp_846c64f_QCAuditGuards(t *testing.T) {
	svc, _, fm, boss := propSetup(t)
	ctx := context.Background()
	rng := rand.New(rand.NewPCG(0x846c64f, 5))

	// Bootstrap admin can never be demoted regardless of admin count.
	promoted := propSignIn(t, svc, fm, "admin2@example.com")
	if _, err := svc.SetUserRole(ctx, boss, promoted.ID, true); err != nil {
		t.Fatal(err)
	}
	promoted.IsAdmin = true
	if _, err := svc.SetUserRole(ctx, promoted, boss.ID, false); !errors.Is(err, service.ErrBootstrapAdmin) {
		t.Fatalf("expected ErrBootstrapAdmin, got %v", err)
	}

	// SafeRedirect rejects scheme-relative, backslash, control chars, and /api endpoints.
	bads := []string{"", "//evil.com", `/\evil.com`, "/api", "/api/posts", "/ok\r\nSet-Cookie: a=1", "http://evil.com"}
	for _, b := range bads {
		if got := service.SafeRedirect(b); got != "/" {
			t.Fatalf("SafeRedirect(%q) = %q, want /", b, got)
		}
	}
	for range 200 {
		s := string([]byte{'/', byte('a' + rng.IntN(26)), '/', byte('0' + rng.IntN(10))})
		if got := service.SafeRedirect(s); got != s {
			t.Fatalf("SafeRedirect(%q) = %q", s, got)
		}
	}
}

// Commit 3ec0c89: fix(changelog): simplify entries and finish the edge states.
func TestBugProp_3ec0c89_ChangelogEdgeStates(t *testing.T) {
	svc, _, fm, boss := propSetup(t)
	ctx := context.Background()
	u := propSignIn(t, svc, fm, "cl@example.com")

	p, err := svc.CreatePost(ctx, u, service.CreatePostInput{Title: "Changelog edge states"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.SetChangelogPublished(ctx, boss, p.ID, true); !errors.Is(err, service.ErrPostNotDone) {
		t.Fatalf("expected ErrPostNotDone on open post, got %v", err)
	}
	_, _, _ = svc.UpdateStatus(ctx, boss, p.ID, service.StatusUpdate{Status: service.StatusDone, Response: "   "})
	if _, err := svc.SetChangelogPublished(ctx, boss, p.ID, true); err == nil {
		t.Fatal("expected error publishing done post with empty response")
	}
	_, _, _ = svc.UpdateStatus(ctx, boss, p.ID, service.StatusUpdate{Status: service.StatusDone, Response: "Now with notes"})
	pub, err := svc.SetChangelogPublished(ctx, boss, p.ID, true)
	if err != nil || pub.ChangelogPublishedAt == nil {
		t.Fatalf("failed publish: %v", err)
	}
	// Moving away from done must automatically unpublish from changelog.
	moved, _, err := svc.UpdateStatus(ctx, boss, p.ID, service.StatusUpdate{Status: service.StatusInProgress, Response: "Reverted"})
	if err != nil || moved.ChangelogPublishedAt != nil {
		t.Fatalf("moving out of done should clear ChangelogPublishedAt, got %v err=%v", moved.ChangelogPublishedAt, err)
	}
}

// Commit 52708bc: fix: make paging and merges consistent, and speed up hot queries.
func TestBugProp_52708bc_PagingAndMergeConsistency(t *testing.T) {
	svc, _, _, boss := propSetup(t)
	ctx := context.Background()
	rng := rand.New(rand.NewPCG(0x52708bc, 7))

	ids := make([]int64, 30)
	for i := range ids {
		p, err := svc.CreatePost(ctx, boss, service.CreatePostInput{Title: fmt.Sprintf("Mergeable idea %02d", i)})
		if err != nil {
			t.Fatal(err)
		}
		ids[i] = p.ID
	}
	merged := map[int64]bool{}
	for range 8 {
		si := rng.IntN(len(ids))
		ti := rng.IntN(len(ids))
		sID, tID := ids[si], ids[ti]
		if sID == tID || merged[sID] || merged[tID] {
			continue
		}
		if _, err := svc.MergePost(ctx, boss, sID, tID); err != nil {
			t.Fatal(err)
		}
		merged[sID] = true
	}

	seen := map[int64]bool{}
	cursor := ""
	for {
		pg, err := svc.ListPosts(ctx, nil, service.ListInput{Sort: "new", Cursor: cursor})
		if err != nil {
			t.Fatal(err)
		}
		for _, p := range pg.Posts {
			if merged[p.ID] {
				t.Fatalf("merged post %d leaked into ListPosts", p.ID)
			}
			if seen[p.ID] {
				t.Fatalf("duplicate post %d across pages", p.ID)
			}
			seen[p.ID] = true
		}
		if pg.NextCursor == "" {
			break
		}
		cursor = pg.NextCursor
	}
	if len(seen) != len(ids)-len(merged) {
		t.Fatalf("got %d visible posts, want %d", len(seen), len(ids)-len(merged))
	}
}

// Commit d4bb1b4: fix(roadmap): make the page keep its promise.
func TestBugProp_d4bb1b4_RoadmapPromise(t *testing.T) {
	svc, _, fm, boss := propSetup(t)
	ctx := context.Background()
	u := propSignIn(t, svc, fm, "rm@example.com")
	rng := rand.New(rand.NewPCG(0xd4bb1b4, 8))
	stages := []service.Status{service.StatusOpen, service.StatusPlanned, service.StatusInProgress, service.StatusDone, service.StatusDeclined}
	want := map[service.StatusKind]int64{}

	for i := range 25 {
		p, err := svc.CreatePost(ctx, boss, service.CreatePostInput{Title: fmt.Sprintf("Roadmap item %02d", i)})
		if err != nil {
			t.Fatal(err)
		}
		st := stages[rng.IntN(len(stages))]
		if st != service.StatusOpen {
			if _, _, err := svc.UpdateStatus(ctx, boss, p.ID, service.StatusUpdate{Status: st, Response: "Updated"}); err != nil {
				t.Fatal(err)
			}
		}
		want[service.StatusKind(st)]++
	}
	rm, err := svc.Roadmap(ctx, u)
	if err != nil {
		t.Fatal(err)
	}
	if rm.Counts.Planned != want[service.KindPlanned] ||
		rm.Counts.InProgress != want[service.KindInProgress] ||
		rm.Counts.Done != want[service.KindDone] ||
		rm.Counts.Declined != want[service.KindDeclined] {
		t.Fatalf("roadmap counts mismatch: got=%+v want=%+v", rm.Counts, want)
	}
	for _, p := range rm.Planned {
		if p.StatusKind != service.KindPlanned {
			t.Fatalf("non-planned post in planned bucket: %+v", p)
		}
	}
	for _, p := range rm.InProgress {
		if p.StatusKind != service.KindInProgress {
			t.Fatalf("non-in_progress post in inProgress bucket: %+v", p)
		}
	}
}

// Commit 2d52598: fix(store): page sort=top by keyset, not OFFSET.
func TestBugProp_2d52598_TopSortKeysetPaging(t *testing.T) {
	svc, st, fm, _ := propSetup(t)
	ctx := context.Background()
	u := propSignIn(t, svc, fm, "top@example.com")
	rng := rand.New(rand.NewPCG(0x2d52598, 9))

	const total = 45
	for i := range total {
		votes := rng.IntN(4) // heavy tie frequency across 0..3 votes
		if _, err := st.DB.ExecContext(ctx, `INSERT INTO posts (author_id, title, body, vote_count) VALUES (?, ?, '', ?)`,
			u.ID, fmt.Sprintf("Top idea %02d", i), votes); err != nil {
			t.Fatal(err)
		}
	}
	seen := map[int64]bool{}
	cursor := ""
	prevVotes, prevID := int64(1<<62), int64(1<<62)
	for {
		pg, err := svc.ListPosts(ctx, u, service.ListInput{Sort: "top", Cursor: cursor})
		if err != nil {
			t.Fatal(err)
		}
		for _, p := range pg.Posts {
			if seen[p.ID] {
				t.Fatalf("duplicate id %d", p.ID)
			}
			seen[p.ID] = true
			if p.Votes > prevVotes || (p.Votes == prevVotes && p.ID >= prevID) {
				t.Fatalf("order violation: (%d,%d) after (%d,%d)", p.Votes, p.ID, prevVotes, prevID)
			}
			prevVotes, prevID = p.Votes, p.ID
		}
		if pg.NextCursor == "" {
			break
		}
		cursor = pg.NextCursor
	}
	if len(seen) != total {
		t.Fatalf("paged %d of %d posts", len(seen), total)
	}
}

// Commit 685dc2f: fix(settings): say so when activity stops at 50.
func TestBugProp_685dc2f_ActivityCapAt50(t *testing.T) {
	svc, st, fm, _ := propSetup(t)
	ctx := context.Background()
	u := propSignIn(t, svc, fm, "act50@example.com")

	for i := range 62 {
		res, err := st.DB.ExecContext(ctx, `INSERT INTO posts (author_id, title, body, vote_count) VALUES (?, ?, '', 1)`,
			u.ID, fmt.Sprintf("Activity idea %02d", i))
		if err != nil {
			t.Fatal(err)
		}
		pid, _ := res.LastInsertId()
		_, _ = st.DB.ExecContext(ctx, `INSERT INTO votes (post_id, user_id) VALUES (?, ?)`, pid, u.ID)
	}
	act, err := svc.UserActivity(ctx, u)
	if err != nil {
		t.Fatal(err)
	}
	if len(act.Submitted) != 50 || len(act.Voted) != 50 {
		t.Fatalf("expected cap at 50, got submitted=%d voted=%d", len(act.Submitted), len(act.Voted))
	}
}

// Commit dfd362a: fix(store): adopt the goose ledger so older databases can open.
func TestBugProp_dfd362a_GooseLedgerAdoption(t *testing.T) {
	ctx := context.Background()
	dbPath := filepath.Join(t.TempDir(), "legacy.db")

	st1, err := store.Open(ctx, dbPath)
	if err != nil {
		t.Fatal(err)
	}
	// Simulate an un-ledgered legacy database missing goose_db_version rows.
	if _, err := st1.DB.ExecContext(ctx, `DROP TABLE IF EXISTS goose_db_version`); err != nil {
		t.Fatal(err)
	}
	_ = st1.Close()

	// Reopening must adopt/reconcile cleanly without recreating or wiping tables.
	st2, err := store.Open(ctx, dbPath)
	if err != nil {
		t.Fatalf("reopen without goose ledger failed: %v", err)
	}
	defer st2.Close()
	if _, err := st2.ListStatuses(ctx); err != nil {
		t.Fatalf("ListStatuses after reopen failed: %v", err)
	}
}
