package service_test

import (
	"bytes"
	"context"
	"encoding/csv"
	"errors"
	"fmt"
	"math"
	"math/rand/v2"
	"strings"
	"testing"
	"time"

	"wada-feedback/internal/service"
)

func TestFormalInvariantsStateMachine(t *testing.T) {
	svc, st, fm, boss := propSetup(t, func(o *service.Options) { o.Plan = "free" })
	ctx := context.Background()
	now := time.Now().UTC()
	svc.Now = func() time.Time { return now }

	alice := propSignIn(t, svc, fm, "alice@example.com")
	bob := propSignIn(t, svc, fm, "bob@example.com")
	carol := propSignIn(t, svc, fm, "carol@example.com")
	users := []*service.User{boss, alice, bob, carol}
	refreshUser := func(u *service.User) *service.User {
		all, err := svc.ListUsers(ctx, boss)
		if err != nil {
			t.Fatal(err)
		}
		for _, x := range all {
			if x.ID == u.ID {
				cp := *u
				cp.IsAdmin = x.IsAdmin
				return &cp
			}
		}
		return u
	}

	rng := rand.New(rand.NewPCG(0xdeadbeef, 0xcafebabe))
	var (
		postIDs         []int64
		commentIDs      []int64
		attachmentIDs   []int64
		maxAttachmentID int64
		prevUpdatedAt   = map[int64]int64{}
		prevSettingsVer = int64(0)
	)
	pngBytes := samplePNG(32, 32, 777)

	assertAllInvariants := func(step int, fullPaging bool) {
		t.Helper()

		// I1 & I2 & I3 & I4: Post counter lockstep, merge graph, status-kind consistency, changelog publish invariant.
		rows, err := st.DB.QueryContext(ctx, `
			SELECT p.id, p.status, COALESCE(p.status_key, ''), s.kind, p.response,
			       p.vote_count, (SELECT COUNT(*) FROM votes v WHERE v.post_id = p.id),
			       p.comment_count, (SELECT COUNT(*) FROM comments c WHERE c.post_id = p.id),
			       p.merged_into_id, p.changelog_published_at, p.updated_at
			FROM posts p
			JOIN statuses s ON s.slug = p.status_key`)
		if err != nil {
			t.Fatalf("step %d query posts: %v", step, err)
		}
		visibleCount := 0
		mergedSet := map[int64]bool{}
		for rows.Next() {
			var (
				id, votes, realVotes, comments, realComments, updatedAt int64
				status, statusKey, statusKind, response                 string
				mergedInto, changelogAt                                 *int64
			)
			if err := rows.Scan(&id, &status, &statusKey, &statusKind, &response, &votes, &realVotes, &comments, &realComments, &mergedInto, &changelogAt, &updatedAt); err != nil {
				t.Fatal(err)
			}
			// I1: counter lockstep (all state-machine posts are non-imported)
			if votes < 0 || comments < 0 {
				t.Fatalf("step %d I1 negative counter post=%d votes=%d comments=%d", step, id, votes, comments)
			}
			if votes != realVotes {
				t.Fatalf("step %d I1 vote_count drift post=%d cached=%d actual=%d", step, id, votes, realVotes)
			}
			if comments != realComments {
				t.Fatalf("step %d I1 comment_count drift post=%d cached=%d actual=%d", step, id, comments, realComments)
			}
			// I3: status == statuses.kind
			if status != statusKind {
				t.Fatalf("step %d I3 status drift post=%d status=%q statuses.kind=%q", step, id, status, statusKind)
			}
			// I2: irreflexive merge
			if mergedInto != nil {
				mergedSet[id] = true
				if *mergedInto == id {
					t.Fatalf("step %d I2 self-merge on post=%d", step, id)
				}
			} else {
				visibleCount++
			}
			// I4: changelog publish invariant
			if changelogAt != nil {
				if status != "done" || strings.TrimSpace(response) == "" || mergedInto != nil {
					t.Fatalf("step %d I4 invalid changelog post=%d status=%q merged=%v resp=%q", step, id, status, mergedInto, response)
				}
			}
			// I7: monotonic updated_at
			if prev, ok := prevUpdatedAt[id]; ok && updatedAt < prev {
				t.Fatalf("step %d I7 updated_at regressed on post=%d: %d < %d", step, id, updatedAt, prev)
			}
			prevUpdatedAt[id] = updatedAt
		}
		_ = rows.Close()

		// Verify all posts matched a status row + I2 depth <= 1
		var totalPosts, matchedPosts, nestedMerges int
		_ = st.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM posts`).Scan(&totalPosts)
		_ = st.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM posts p JOIN statuses s ON s.slug = p.status_key`).Scan(&matchedPosts)
		if totalPosts != matchedPosts {
			t.Fatalf("step %d I3 orphan post status_key (%d vs %d)", step, totalPosts, matchedPosts)
		}
		_ = st.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM posts p JOIN posts t ON t.id = p.merged_into_id WHERE t.merged_into_id IS NOT NULL`).Scan(&nestedMerges)
		if nestedMerges != 0 {
			t.Fatalf("step %d I2 merge depth > 1 count=%d", step, nestedMerges)
		}

		// I3: >= 1 status per kind + exact statuses.post_count
		sRows, err := st.DB.QueryContext(ctx, `
			SELECT s.slug, s.kind, s.post_count,
			       (SELECT COUNT(*) FROM posts p WHERE p.status_key = s.slug AND p.merged_into_id IS NULL)
			FROM statuses s`)
		if err != nil {
			t.Fatal(err)
		}
		kinds := map[string]int{}
		for sRows.Next() {
			var slug, kind string
			var cached, actual int64
			if err := sRows.Scan(&slug, &kind, &cached, &actual); err != nil {
				t.Fatal(err)
			}
			kinds[kind]++
			if cached != actual {
				t.Fatalf("step %d I3 status %q post_count=%d actual=%d", step, slug, cached, actual)
			}
		}
		_ = sRows.Close()
		for _, k := range []string{"open", "planned", "in_progress", "done", "declined"} {
			if kinds[k] < 1 {
				t.Fatalf("step %d I3 missing status kind %q", step, k)
			}
		}

		// I5: >=1 admin, bootstrap immunity, free plan seat cap <= 3
		var adminCnt int
		_ = st.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM users WHERE role = 'admin'`).Scan(&adminCnt)
		if adminCnt < 1 || adminCnt > service.FreeAdminSeats {
			t.Fatalf("step %d I5 adminCnt=%d out of [1, %d]", step, adminCnt, service.FreeAdminSeats)
		}
		var bossRole string
		_ = st.DB.QueryRowContext(ctx, `SELECT role FROM users WHERE id = ?`, boss.ID).Scan(&bossRole)
		if bossRole != "admin" {
			t.Fatalf("step %d I5 bootstrap admin demoted to %q", step, bossRole)
		}

		// I8: attachment xor owner invariant
		var dualOwner int
		_ = st.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM attachments WHERE post_id IS NOT NULL AND comment_id IS NOT NULL`).Scan(&dualOwner)
		if dualOwner != 0 {
			t.Fatalf("step %d I8 attachment linked to both post and comment", step)
		}

		// I9 & I2 & I11: pagination disjoint/lossless & cache coherence (periodic + final)
		if fullPaging {
			for _, sort := range []string{"top", "new"} {
				seen, cursor := map[int64]bool{}, ""
				for {
					pg, err := svc.ListPosts(ctx, nil, service.ListInput{Sort: sort, Cursor: cursor})
					if err != nil {
						t.Fatalf("step %d I9 ListPosts(%s) err=%v", step, sort, err)
					}
					for _, p := range pg.Posts {
						if mergedSet[p.ID] {
							t.Fatalf("step %d I2 merged source %d appeared in %s", step, p.ID, sort)
						}
						if seen[p.ID] {
							t.Fatalf("step %d I9 duplicate post %d in %s", step, p.ID, sort)
						}
						seen[p.ID] = true
					}
					if pg.NextCursor == "" {
						break
					}
					cursor = pg.NextCursor
				}
				if len(seen) != visibleCount {
					t.Fatalf("step %d I9 %s paged=%d visible=%d", step, sort, len(seen), visibleCount)
				}
			}
		}
	}

	statusesList := []service.Status{service.StatusOpen, service.StatusPlanned, service.StatusInProgress, service.StatusDone, service.StatusDeclined}

	for step := range 260 {
		now = now.Add(time.Duration(rng.IntN(10)) * time.Second)
		actor := refreshUser(users[rng.IntN(len(users))])

		switch op := rng.IntN(14); op {
		case 0, 1, 2: // CreatePost (bypass hourly throttle by stepping clock when non-admin hits cap)
			p, err := svc.CreatePost(ctx, actor, service.CreatePostInput{
				Title: fmt.Sprintf("State machine idea %03d", step),
				Body:  fmt.Sprintf("Generated body %d", rng.IntN(100)),
			})
			if errors.Is(err, service.ErrTooManyPosts) {
				now = now.Add(61 * time.Minute)
				p, err = svc.CreatePost(ctx, actor, service.CreatePostInput{Title: fmt.Sprintf("State machine idea %03d", step)})
			}
			if err != nil {
				t.Fatalf("step %d CreatePost err=%v", step, err)
			}
			postIDs = append(postIDs, p.ID)

		case 3: // UpdateStatus
			if len(postIDs) == 0 {
				break
			}
			pid := postIDs[rng.IntN(len(postIDs))]
			stChoice := statusesList[rng.IntN(len(statusesList))]
			pub := rng.IntN(2) == 1
			_, _, _ = svc.UpdateStatus(ctx, boss, pid, service.StatusUpdate{
				Status: stChoice, Response: fmt.Sprintf("Resp %d", step), PublishChangelog: &pub,
			})

		case 4: // ToggleVote
			if len(postIDs) == 0 {
				break
			}
			pid := postIDs[rng.IntN(len(postIDs))]
			_, _ = svc.ToggleVote(ctx, actor, pid)

		case 5: // CreateComment
			if len(postIDs) == 0 {
				break
			}
			pid := postIDs[rng.IntN(len(postIDs))]
			c, err := svc.CreateComment(ctx, actor, pid, fmt.Sprintf("Comment %d", step), nil)
			if err == nil {
				commentIDs = append(commentIDs, c.ID)
			}

		case 6: // DeleteComment
			if len(commentIDs) == 0 {
				break
			}
			cid := commentIDs[rng.IntN(len(commentIDs))]
			_ = svc.DeleteComment(ctx, boss, cid)

		case 7: // MergePost
			if len(postIDs) < 2 {
				break
			}
			sid, tid := postIDs[rng.IntN(len(postIDs))], postIDs[rng.IntN(len(postIDs))]
			_, _ = svc.MergePost(ctx, boss, sid, tid)

		case 8: // DeletePost
			if len(postIDs) > 3 && rng.IntN(3) == 0 {
				pid := postIDs[rng.IntN(len(postIDs))]
				_ = svc.DeletePost(ctx, boss, pid)
			}

		case 9: // Upload & maybe delete attachment
			att, err := svc.UploadAttachment(ctx, actor, "pic.png", pngBytes)
			if err == nil {
				if att.ID <= maxAttachmentID {
					t.Fatalf("step %d I8 attachment ID reused/non-monotonic: %d <= %d", step, att.ID, maxAttachmentID)
				}
				maxAttachmentID = att.ID
				attachmentIDs = append(attachmentIDs, att.ID)
				if len(attachmentIDs) > 2 && rng.IntN(2) == 0 {
					_ = svc.DeleteAttachment(ctx, boss, attachmentIDs[rng.IntN(len(attachmentIDs))])
				}
			}

		case 10: // SetPostCategory
			if len(postIDs) > 0 {
				_, _ = setPostCategory(svc, ctx, boss, postIDs[rng.IntN(len(postIDs))], nil)
			}

		case 11: // Create / Delete Category
			cat, err := svc.CreateCategory(ctx, boss, fmt.Sprintf("Topic %d", step))
			if err == nil && rng.IntN(2) == 0 {
				_ = svc.DeleteCategory(ctx, boss, cat.ID)
			}

		case 12: // UpdateAdminSettings (strict version)
			cur, err := svc.GetAdminSettings(ctx, boss)
			if err != nil {
				t.Fatal(err)
			}
			sn := fmt.Sprintf("Acme %d", step)
			next, err := svc.UpdateAdminSettings(ctx, boss, service.UpdateSettingsInput{SiteName: &sn, Version: cur.Version})
			if err != nil {
				t.Fatalf("step %d UpdateAdminSettings failed: %v", step, err)
			}
			var ver int64
			_, _ = fmt.Sscan(next.Version, &ver)
			if ver <= prevSettingsVer {
				t.Fatalf("step %d I7 settings_version non-monotonic: %d <= %d", step, ver, prevSettingsVer)
			}
			prevSettingsVer = ver

		case 13: // SetUserRole on non-bootstrap users
			target := users[1+rng.IntN(len(users)-1)]
			_, _ = svc.SetUserRole(ctx, boss, target.ID, rng.IntN(2) == 1)
		}

		assertAllInvariants(step, step%25 == 0 || step == 259)
	}
}

func TestCounterexample_I1_VoteCountOverflowSaturation(t *testing.T) {
	svc, st, fm, boss := propSetup(t)
	ctx := context.Background()
	u := propSignIn(t, svc, fm, "ov@example.com")
	p, err := svc.CreatePost(ctx, u, service.CreatePostInput{Title: "Near max int64 vote count"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.DB.ExecContext(ctx, `UPDATE posts SET vote_count = ? WHERE id = ?`, int64(math.MaxInt64), p.ID); err != nil {
		t.Fatal(err)
	}
	res, err := svc.ToggleVote(ctx, boss, p.ID)
	if err != nil {
		t.Fatalf("ToggleVote at MaxInt64 overflowed: %v", err)
	}
	if res.Votes != math.MaxInt64 {
		t.Fatalf("expected saturated MaxInt64, got %d", res.Votes)
	}
}

func TestCounterexample_I2_SetPostCategoryOnMergedSource(t *testing.T) {
	svc, _, _, boss := propSetup(t)
	ctx := context.Background()
	cat, _ := svc.CreateCategory(ctx, boss, "UI")
	src, _ := svc.CreatePost(ctx, boss, service.CreatePostInput{Title: "Merged source idea"})
	dst, _ := svc.CreatePost(ctx, boss, service.CreatePostInput{Title: "Merged target idea"})
	if _, err := svc.MergePost(ctx, boss, src.ID, dst.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := setPostCategory(svc, ctx, boss, src.ID, &cat.ID); !errors.Is(err, service.ErrPostMerged) {
		t.Fatalf("SetPostCategory on merged source returned %v, want ErrPostMerged", err)
	}
}

func TestCounterexample_I2_DeleteAttachmentOnMergedSource(t *testing.T) {
	svc, _, _, boss := propSetup(t)
	ctx := context.Background()
	att, err := svc.UploadAttachment(ctx, boss, "shot.png", samplePNG(32, 32, 2))
	if err != nil {
		t.Fatal(err)
	}
	src, err := svc.CreatePost(ctx, boss, service.CreatePostInput{Title: "Source with image", AttachmentIDs: []int64{att.ID}})
	if err != nil {
		t.Fatal(err)
	}
	dst, _ := svc.CreatePost(ctx, boss, service.CreatePostInput{Title: "Merge destination"})
	if _, err := svc.MergePost(ctx, boss, src.ID, dst.ID); err != nil {
		t.Fatal(err)
	}
	// Even an admin must be blocked from mutating/deleting attachments on a merged source post.
	if err := svc.DeleteAttachment(ctx, boss, att.ID); !errors.Is(err, service.ErrPostMerged) {
		t.Fatalf("DeleteAttachment on merged source by admin = %v, want ErrPostMerged", err)
	}
}

func TestCounterexample_I3_StatusPostCountTriggerLockstep(t *testing.T) {
	svc, st, _, boss := propSetup(t)
	ctx := context.Background()
	p1, _ := svc.CreatePost(ctx, boss, service.CreatePostInput{Title: "Status count post 1"})
	p2, _ := svc.CreatePost(ctx, boss, service.CreatePostInput{Title: "Status count post 2"})
	_, _, _ = svc.UpdateStatus(ctx, boss, p1.ID, service.StatusUpdate{Status: service.StatusPlanned, Response: "Planned"})
	_, _ = svc.MergePost(ctx, boss, p1.ID, p2.ID) // merged source excluded from statuses.post_count

	defs, err := svc.ListStatuses(ctx)
	if err != nil {
		t.Fatal(err)
	}
	counts := map[string]int64{}
	for _, d := range defs {
		counts[d.Slug] = d.PostCount
	}
	if counts["open"] != 1 || counts["planned"] != 0 {
		t.Fatalf("trigger status counts unexpected after merge: %+v", counts)
	}
	var dbPlanned int64
	_ = st.DB.QueryRowContext(ctx, `SELECT post_count FROM statuses WHERE slug = 'planned'`).Scan(&dbPlanned)
	if dbPlanned != 0 {
		t.Fatalf("db statuses.post_count = %d, want 0", dbPlanned)
	}
}

func TestCounterexample_I4_ChangelogRequiresDoneNonEmptyNonMerged(t *testing.T) {
	svc, _, _, boss := propSetup(t)
	ctx := context.Background()
	p, _ := svc.CreatePost(ctx, boss, service.CreatePostInput{Title: "Publish target"})
	dst, _ := svc.CreatePost(ctx, boss, service.CreatePostInput{Title: "Other target"})
	_, _, _ = svc.UpdateStatus(ctx, boss, p.ID, service.StatusUpdate{Status: service.StatusDone, Response: "Shipped"})
	_, _ = svc.SetChangelogPublished(ctx, boss, p.ID, true)
	if _, err := svc.MergePost(ctx, boss, p.ID, dst.ID); err != nil {
		t.Fatal(err)
	}
	cl, err := svc.Changelog(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(cl.Posts) != 0 {
		t.Fatalf("merged post remained on changelog: %+v", cl.Posts)
	}
}

func TestCounterexample_I5_AdminSeatsAndBootstrapImmunity(t *testing.T) {
	svc, _, fm, boss := propSetup(t, func(o *service.Options) { o.Plan = "free" })
	ctx := context.Background()
	a1 := propSignIn(t, svc, fm, "a1@example.com")
	a2 := propSignIn(t, svc, fm, "a2@example.com")
	a3 := propSignIn(t, svc, fm, "a3@example.com")
	if _, err := svc.SetUserRole(ctx, boss, a1.ID, true); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.SetUserRole(ctx, boss, a2.ID, true); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.SetUserRole(ctx, boss, a3.ID, true); !errors.Is(err, service.ErrAdminLimit) {
		t.Fatalf("4th admin expected ErrAdminLimit, got %v", err)
	}
	if _, err := svc.SetUserRole(ctx, boss, boss.ID, false); !errors.Is(err, service.ErrBootstrapAdmin) {
		t.Fatalf("bootstrap demote expected ErrBootstrapAdmin, got %v", err)
	}
}

func TestCounterexample_I6_ReadOnlyTokenNoMutationSideEffects(t *testing.T) {
	svc, st, _, boss := propSetup(t)
	ctx := context.Background()
	tok, err := svc.CreateAPIToken(ctx, boss, "ci", "read")
	if err != nil {
		t.Fatal(err)
	}
	genBefore := st.WriteGen()
	for _, m := range []string{"POST", "PUT", "PATCH", "DELETE"} {
		if _, err := svc.APITokenUser(ctx, tok.Token, m); !errors.Is(err, service.ErrTokenReadOnly) {
			t.Fatalf("method %s expected ErrTokenReadOnly, got %v", m, err)
		}
	}
	if st.WriteGen() != genBefore {
		t.Fatalf("rejected read-only write check mutated SQLite: gen %d -> %d", genBefore, st.WriteGen())
	}
}

func TestCounterexample_I7_SameSecondOptimisticLockMonotonic(t *testing.T) {
	svc, _, _, boss := propSetup(t)
	ctx := context.Background()
	frozen := time.Unix(1_800_000_000, 0).UTC()
	svc.Now = func() time.Time { return frozen }

	p, _ := svc.CreatePost(ctx, boss, service.CreatePostInput{Title: "Same second lock test"})
	stale := p.UpdatedAt.Unix()
	p2, _, err := svc.UpdateStatus(ctx, boss, p.ID, service.StatusUpdate{
		Status: service.StatusPlanned, Response: "First", ExpectedUpdatedAt: stale,
	})
	if err != nil {
		t.Fatal(err)
	}
	if p2.UpdatedAt.Unix() <= stale {
		t.Fatalf("updated_at did not advance within same frozen second: %d -> %d", stale, p2.UpdatedAt.Unix())
	}
	if _, _, err := svc.UpdateStatus(ctx, boss, p.ID, service.StatusUpdate{
		Status: service.StatusInProgress, Response: "Stale", ExpectedUpdatedAt: stale,
	}); !errors.Is(err, service.ErrPostChanged) {
		t.Fatalf("expected ErrPostChanged for same-second stale update, got %v", err)
	}
}

func TestCounterexample_I8_AttachmentIDNeverReusedAndQuotaCap(t *testing.T) {
	raw := samplePNG(48, 48, 8)
	svc, _, _, boss := propSetup(t, func(o *service.Options) { o.StorageQuotaBytes = int64(len(raw)) * 3 })
	ctx := context.Background()
	a1, err := svc.UploadAttachment(ctx, boss, "1.png", raw)
	if err != nil {
		t.Fatal(err)
	}
	if err := svc.DeleteAttachment(ctx, boss, a1.ID); err != nil {
		t.Fatal(err)
	}
	a2, err := svc.UploadAttachment(ctx, boss, "2.png", raw)
	if err != nil {
		t.Fatal(err)
	}
	if a2.ID <= a1.ID {
		t.Fatalf("attachment AUTOINCREMENT ID reused: %d <= %d", a2.ID, a1.ID)
	}
}

func TestCounterexample_I9_NotificationsIDOrderingImmuneToClockSkew(t *testing.T) {
	svc, st, fm, boss := propSetup(t)
	ctx := context.Background()
	u := propSignIn(t, svc, fm, "notif@example.com")
	p, _ := svc.CreatePost(ctx, u, service.CreatePostInput{Title: "Clock skew notifications"})

	// Insert >50 notifications with skewed backwards timestamps; keyset id DESC ordering must remain lossless & disjoint.
	for i := range 55 {
		ts := int64(1_800_000_000 - i*100) // backwards timestamp skew
		if _, err := st.DB.ExecContext(ctx,
			`INSERT INTO notifications (user_id, post_id, kind, status, created_at) VALUES (?, ?, 'status', 'planned', ?)`,
			u.ID, p.ID, ts); err != nil {
			t.Fatal(err)
		}
	}
	_ = boss
	seen := map[int64]bool{}
	var before int64
	for {
		pg, err := svc.Notifications(ctx, u, before)
		if err != nil {
			t.Fatal(err)
		}
		for _, n := range pg.Notifications {
			if seen[n.ID] {
				t.Fatalf("duplicate notification ID %d", n.ID)
			}
			seen[n.ID] = true
		}
		if pg.Next == "" {
			break
		}
		_, _ = fmt.Sscan(pg.Next, &before)
	}
	if len(seen) != 55 {
		t.Fatalf("paged %d notifications, want 55", len(seen))
	}
}

func TestCounterexample_I10_SafeRedirectAPIAndCSVFormulaInjection(t *testing.T) {
	svc, _, _, boss := propSetup(t)
	ctx := context.Background()
	for _, p := range []string{"/api", "/api/posts", "//evil.com", `/\evil.com`, "/ok\x00"} {
		if got := service.SafeRedirect(p); got != "/" {
			t.Fatalf("SafeRedirect(%q) = %q, want /", p, got)
		}
	}
	for _, title := range []string{"+1e5 formula", "-Inf inject", "=CMD()"} {
		_, err := svc.CreatePost(ctx, boss, service.CreatePostInput{Title: title, Body: "-42.5"})
		if err != nil {
			t.Fatal(err)
		}
	}
	var buf bytes.Buffer
	if err := svc.ExportCSV(ctx, boss, "ideas", &buf); err != nil {
		t.Fatal(err)
	}
	recs, err := csv.NewReader(&buf).ReadAll()
	if err != nil {
		t.Fatal(err)
	}
	for _, rec := range recs[1:] {
		if !strings.HasPrefix(rec[0], "'") {
			t.Fatalf("dangerous formula cell not escaped: %q", rec[0])
		}
		if rec[1] != "-42.5" {
			t.Fatalf("finite negative number mangled: %q", rec[1])
		}
	}
}

func TestCounterexample_I11_AnalyticsExcludesMergedSourceAndCacheCoherence(t *testing.T) {
	svc, _, fm, boss := propSetup(t)
	ctx := context.Background()
	u := propSignIn(t, svc, fm, "ana@example.com")

	p1, _ := svc.CreatePost(ctx, u, service.CreatePostInput{Title: "Source before merge"})
	p2, _ := svc.CreatePost(ctx, boss, service.CreatePostInput{Title: "Target before merge"})
	// Same user u votes on p2 as well: both posts have votes rows, total votes=3 across p1+p2, but merged p1 must be ignored by analytics.
	_, _ = svc.ToggleVote(ctx, u, p2.ID)
	genBefore := svc.CacheGen()
	_, err := svc.MergePost(ctx, boss, p1.ID, p2.ID)
	if err != nil {
		t.Fatal(err)
	}
	if svc.CacheGen() == genBefore {
		t.Fatalf("WriteGen/CacheGen did not advance on MergePost commit")
	}
	ins, err := svc.Insights(ctx, boss)
	if err != nil {
		t.Fatal(err)
	}
	if ins.Current.Ideas != 1 || ins.Current.Votes != 2 {
		t.Fatalf("analytics counted merged source: ideas=%d votes=%d, want 1 and 2", ins.Current.Ideas, ins.Current.Votes)
	}
}
