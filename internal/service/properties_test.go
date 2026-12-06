package service_test

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"math/rand"
	"strings"
	"testing"

	"wada-feedback/internal/service"
	"wada-feedback/internal/store"
)

// These are property tests over the state transitions that the HTTP layer
// exposes. They are seeded, so a failure prints a reproducible seed.

func assertCounters(t *testing.T, st *store.Store) {
	t.Helper()
	ctx := context.Background()
	rows, err := st.DB.QueryContext(ctx, `
		SELECT p.id, p.vote_count, (SELECT COUNT(*) FROM votes v WHERE v.post_id = p.id),
		       p.comment_count, (SELECT COUNT(*) FROM comments c WHERE c.post_id = p.id)
		FROM posts p`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	for rows.Next() {
		var id, votes, voteRows, comments, commentRows int64
		if err := rows.Scan(&id, &votes, &voteRows, &comments, &commentRows); err != nil {
			t.Fatal(err)
		}
		if votes != voteRows {
			t.Fatalf("post %d: vote_count=%d but %d vote rows", id, votes, voteRows)
		}
		if comments != commentRows {
			t.Fatalf("post %d: comment_count=%d but %d comment rows", id, comments, commentRows)
		}
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
}

func assertAdminExists(t *testing.T, st *store.Store) {
	t.Helper()
	var n int
	if err := st.DB.QueryRow(`SELECT COUNT(*) FROM users WHERE role = 'admin'`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n < 1 {
		t.Fatal("last admin invariant broken: no admin remains")
	}
}

// assertMergeShape verifies every merged_into_id points at a real, different
// post and that following the links cannot loop. Chains are allowed.
func assertMergeShape(t *testing.T, st *store.Store) {
	t.Helper()
	rows, err := st.DB.Query(`SELECT id, merged_into_id FROM posts`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	next := map[int64]int64{}
	for rows.Next() {
		var id int64
		var merged sql.NullInt64
		if err := rows.Scan(&id, &merged); err != nil {
			t.Fatal(err)
		}
		if merged.Valid {
			if merged.Int64 == id {
				t.Fatalf("post %d merged into itself", id)
			}
			next[id] = merged.Int64
		}
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	for start := range next {
		seen := map[int64]bool{start: true}
		for id := start; ; {
			target, ok := next[id]
			if !ok {
				break
			}
			if seen[target] {
				t.Fatalf("merge cycle through post %d", target)
			}
			seen[target] = true
			id = target
		}
	}
}

func signInMany(t *testing.T, svc *service.Service, fm *fakeMail, emails ...string) []*service.User {
	t.Helper()
	out := make([]*service.User, len(emails))
	for i, email := range emails {
		out[i] = signIn(t, svc, fm, email)
	}
	return out
}

// A vote toggle must keep the denormalized counter and the vote rows in
// lockstep, in both directions, for any interleaving and any user/post pair.
func TestPropertyVoteCounters(t *testing.T) {
	for seed := int64(1); seed <= 3; seed++ {
		t.Run(fmt.Sprintf("seed=%d", seed), func(t *testing.T) {
			fm := &fakeMail{}
			svc, st := newTestServiceWithStore(t, fm)
			ctx := context.Background()
			users := signInMany(t, svc, fm, "a@example.com", "b@example.com", "c@example.com")
			posts := make([]*service.Post, 4)
			for i := range posts {
				p, err := svc.CreatePost(ctx, users[i%len(users)], service.CreatePostInput{
					Title: fmt.Sprintf("Property idea number %d", i),
				})
				if err != nil {
					t.Fatal(err)
				}
				posts[i] = p
			}

			rng := rand.New(rand.NewSource(seed))
			for step := 0; step < 120; step++ {
				u := users[rng.Intn(len(users))]
				p := posts[rng.Intn(len(posts))]
				res, err := svc.ToggleVote(ctx, u, p.ID)
				if err != nil {
					t.Fatalf("step %d: %v", step, err)
				}
				var rows int64
				var exists bool
				if err := st.DB.QueryRowContext(ctx,
					`SELECT COUNT(*), EXISTS (SELECT 1 FROM votes WHERE post_id = ? AND user_id = ?) FROM votes WHERE post_id = ?`,
					p.ID, u.ID, p.ID).Scan(&rows, &exists); err != nil {
					t.Fatal(err)
				}
				if res.Votes != rows || res.Voted != exists {
					t.Fatalf("step %d: result=%+v rows=%d exists=%v", step, res, rows, exists)
				}
				assertCounters(t, st)
			}

			// Toggling twice is the identity for every user/post pair.
			for _, u := range users {
				for _, p := range posts {
					before, err := svc.GetPost(ctx, u, p.ID)
					if err != nil {
						t.Fatal(err)
					}
					if _, err := svc.ToggleVote(ctx, u, p.ID); err != nil {
						t.Fatal(err)
					}
					if _, err := svc.ToggleVote(ctx, u, p.ID); err != nil {
						t.Fatal(err)
					}
					after, err := svc.GetPost(ctx, u, p.ID)
					if err != nil {
						t.Fatal(err)
					}
					if before.Votes != after.Votes || before.Voted != after.Voted {
						t.Fatalf("toggle twice changed post %d: before=%+v after=%+v", p.ID, before, after)
					}
				}
			}
			assertCounters(t, st)
		})
	}
}

// Comment create/delete, in any order, must keep comment_count equal to the
// number of rows and never go negative.
func TestPropertyCommentCounters(t *testing.T) {
	for seed := int64(1); seed <= 3; seed++ {
		t.Run(fmt.Sprintf("seed=%d", seed), func(t *testing.T) {
			fm := &fakeMail{}
			svc, st := newTestServiceWithStore(t, fm)
			ctx := context.Background()
			admin := signIn(t, svc, fm, "boss@acme.com")
			author := signIn(t, svc, fm, "author@example.com")
			posts := make([]*service.Post, 3)
			for i := range posts {
				p, err := svc.CreatePost(ctx, author, service.CreatePostInput{
					Title: fmt.Sprintf("Commented idea number %d", i),
				})
				if err != nil {
					t.Fatal(err)
				}
				posts[i] = p
			}

			rng := rand.New(rand.NewSource(seed))
			var ids []int64
			for step := 0; step < 80; step++ {
				if len(ids) > 0 && rng.Intn(2) == 0 {
					i := rng.Intn(len(ids))
					if err := svc.DeleteComment(ctx, admin, ids[i]); err != nil {
						t.Fatalf("step %d delete %d: %v", step, ids[i], err)
					}
					ids = append(ids[:i], ids[i+1:]...)
				} else {
					p := posts[rng.Intn(len(posts))]
					c, err := svc.CreateComment(ctx, admin, p.ID,
						fmt.Sprintf("Comment %d %s", step, randomText(rng, 20)), nil)
					if err != nil {
						t.Fatalf("step %d create: %v", step, err)
					}
					ids = append(ids, c.ID)
				}
				assertCounters(t, st)
			}

			postOf := map[int64]int64{}
			for _, id := range ids {
				var postID int64
				if err := st.DB.QueryRow(`SELECT post_id FROM comments WHERE id = ?`, id).Scan(&postID); err != nil {
					t.Fatal(err)
				}
				postOf[id] = postID
			}
			for _, id := range ids {
				if err := svc.DeleteComment(ctx, admin, id); err != nil {
					t.Fatalf("cleanup delete %d: %v", id, err)
				}
			}
			for id, postID := range postOf {
				page, err := svc.ListComments(ctx, postID, 0)
				if err != nil {
					t.Fatal(err)
				}
				for _, c := range page.Comments {
					if c.ID == id {
						t.Fatalf("comment %d still listed after deletion", id)
					}
				}
			}
			// Deleting an already-deleted comment is a not-found, not a counter decrement.
			if len(ids) > 0 {
				if err := svc.DeleteComment(ctx, admin, ids[0]); !errors.Is(err, service.ErrCommentGone) {
					t.Fatalf("second delete: %v", err)
				}
			}
			assertCounters(t, st)
		})
	}
}

// Deleting a canonical post must not release its merged duplicates back onto
// the board. Authors cannot delete such a post; admins remove the duplicates
// with it.
func TestDeleteTargetCascadesMergedSources(t *testing.T) {
	fm := &fakeMail{}
	svc, _ := newTestServiceWithStore(t, fm)
	ctx := context.Background()
	admin := signIn(t, svc, fm, "boss@acme.com")
	author := signIn(t, svc, fm, "author@example.com")
	other := signIn(t, svc, fm, "other@example.com")

	target, err := svc.CreatePost(ctx, author, service.CreatePostInput{Title: "Canonical target idea"})
	if err != nil {
		t.Fatal(err)
	}
	source, err := svc.CreatePost(ctx, other, service.CreatePostInput{Title: "Merged duplicate idea"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.MergePost(ctx, admin, source.ID, target.ID); err != nil {
		t.Fatal(err)
	}

	if err := svc.DeletePost(ctx, author, target.ID); !errors.Is(err, service.ErrPostHasMerged) {
		t.Fatalf("author deleting a merged target: %v", err)
	}
	if _, err := svc.GetPost(ctx, admin, target.ID); err != nil {
		t.Fatalf("target disappeared after rejected delete: %v", err)
	}
	if _, err := svc.GetPost(ctx, admin, source.ID); err != nil {
		t.Fatalf("source disappeared after rejected delete: %v", err)
	}

	if err := svc.DeletePost(ctx, admin, target.ID); err != nil {
		t.Fatal(err)
	}
	for _, id := range []int64{target.ID, source.ID} {
		if _, err := svc.GetPost(ctx, admin, id); !errors.Is(err, service.ErrPostNotFound) {
			t.Fatalf("post %d after cascade delete: %v", id, err)
		}
	}
	list, err := svc.ListPosts(ctx, nil, service.ListInput{})
	if err != nil {
		t.Fatal(err)
	}
	if len(list.Posts) != 0 {
		t.Fatalf("board after cascade delete: %+v", list.Posts)
	}
}

// Activity must not show an idea that the board hides. Votes follow merge
// links to the final canonical post; authored duplicates drop out.
func TestActivityFollowsMergeToCanonicalPost(t *testing.T) {
	fm := &fakeMail{}
	svc, st := newTestServiceWithStore(t, fm)
	ctx := context.Background()
	admin := signIn(t, svc, fm, "boss@acme.com")
	lan := signIn(t, svc, fm, "lan@example.com")
	minh := signIn(t, svc, fm, "minh@example.com")
	kim := signIn(t, svc, fm, "kim@example.com")

	a, err := svc.CreatePost(ctx, lan, service.CreatePostInput{Title: "Duplicate alpha idea"})
	if err != nil {
		t.Fatal(err)
	}
	b, err := svc.CreatePost(ctx, minh, service.CreatePostInput{Title: "Duplicate beta idea"})
	if err != nil {
		t.Fatal(err)
	}
	c, err := svc.CreatePost(ctx, kim, service.CreatePostInput{Title: "Canonical gamma idea"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.ToggleVote(ctx, minh, a.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.MergePost(ctx, admin, a.ID, b.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.MergePost(ctx, admin, b.ID, c.ID); err != nil {
		t.Fatal(err)
	}
	var linked int64
	if err := st.DB.QueryRow(`SELECT merged_into_id FROM posts WHERE id = ?`, a.ID).Scan(&linked); err != nil {
		t.Fatal(err)
	}
	if linked != c.ID {
		t.Fatalf("merge chain not flattened: A points at %d, want %d", linked, c.ID)
	}
	ga, err := svc.GetPost(ctx, admin, a.ID)
	if err != nil || ga.MergedInto == nil || ga.MergedInto.ID != c.ID {
		t.Fatalf("A mergedInto = %+v (err=%v), want %d", ga.MergedInto, err, c.ID)
	}

	for _, u := range []*service.User{lan, minh} {
		act, err := svc.UserActivity(ctx, u)
		if err != nil {
			t.Fatal(err)
		}
		if len(act.Voted) != 1 || act.Voted[0].ID != c.ID {
			t.Fatalf("user %d voted activity = %+v, want only canonical %d", u.ID, act.Voted, c.ID)
		}
	}
	act, err := svc.UserActivity(ctx, lan)
	if err != nil {
		t.Fatal(err)
	}
	if len(act.Submitted) != 0 {
		t.Fatalf("submitted activity still lists merged post: %+v", act.Submitted)
	}
}

// Merging must transfer the union of voters exactly once, keep the target
// counter honest, and never create self-links or cycles.
func TestPropertyMergeVoteUnion(t *testing.T) {
	fm := &fakeMail{}
	svc, st := newTestServiceWithStore(t, fm)
	ctx := context.Background()
	admin := signIn(t, svc, fm, "boss@acme.com")
	users := signInMany(t, svc, fm, "a@example.com", "b@example.com", "c@example.com", "d@example.com")

	for pair := 0; pair < 4; pair++ {
		source, err := svc.CreatePost(ctx, users[pair%len(users)], service.CreatePostInput{
			Title: fmt.Sprintf("Duplicate source idea %d", pair),
		})
		if err != nil {
			t.Fatal(err)
		}
		target, err := svc.CreatePost(ctx, users[(pair+1)%len(users)], service.CreatePostInput{
			Title: fmt.Sprintf("Canonical target idea %d", pair),
		})
		if err != nil {
			t.Fatal(err)
		}

		rng := rand.New(rand.NewSource(int64(pair + 1)))
		for _, p := range []*service.Post{source, target} {
			for _, u := range users {
				if rng.Intn(2) == 0 {
					if _, err := svc.ToggleVote(ctx, u, p.ID); err != nil {
						t.Fatal(err)
					}
				}
			}
		}
		before := map[int64]bool{}
		for _, p := range []*service.Post{source, target} {
			rows, err := st.DB.QueryContext(ctx, `SELECT user_id FROM votes WHERE post_id = ?`, p.ID)
			if err != nil {
				t.Fatal(err)
			}
			for rows.Next() {
				var uid int64
				if err := rows.Scan(&uid); err != nil {
					t.Fatal(err)
				}
				before[uid] = true
			}
			rows.Close()
		}

		merged, err := svc.MergePost(ctx, admin, source.ID, target.ID)
		if err != nil {
			t.Fatal(err)
		}
		if merged.MergedInto == nil || merged.MergedInto.ID != target.ID {
			t.Fatalf("merge result: %+v", merged)
		}

		after := map[int64]bool{}
		var targetCount int64
		if err := st.DB.QueryRowContext(ctx, `SELECT vote_count FROM posts WHERE id = ?`, target.ID).Scan(&targetCount); err != nil {
			t.Fatal(err)
		}
		rows, err := st.DB.QueryContext(ctx, `SELECT user_id FROM votes WHERE post_id = ?`, target.ID)
		if err != nil {
			t.Fatal(err)
		}
		for rows.Next() {
			var uid int64
			if err := rows.Scan(&uid); err != nil {
				t.Fatal(err)
			}
			after[uid] = true
		}
		rows.Close()
		if len(after) != len(before) {
			t.Fatalf("pair %d: target voters=%d, want union=%d", pair, len(after), len(before))
		}
		for uid := range before {
			if !after[uid] {
				t.Fatalf("pair %d: voter %d was not transferred", pair, uid)
			}
		}
		if targetCount != int64(len(before)) {
			t.Fatalf("pair %d: target vote_count=%d, want %d", pair, targetCount, len(before))
		}
		assertCounters(t, st)
		assertMergeShape(t, st)

		list, err := svc.ListPosts(ctx, nil, service.ListInput{})
		if err != nil {
			t.Fatal(err)
		}
		for _, p := range list.Posts {
			if p.ID == source.ID {
				t.Fatalf("merged post %d is still on the board", source.ID)
			}
		}
	}
}

// No sequence of promote/demote operations may remove the last admin.
func TestPropertyLastAdmin(t *testing.T) {
	for seed := int64(1); seed <= 3; seed++ {
		t.Run(fmt.Sprintf("seed=%d", seed), func(t *testing.T) {
			fm := &fakeMail{}
			svc, st := newTestServiceWithStore(t, fm)
			ctx := context.Background()
			admin := signIn(t, svc, fm, "boss@acme.com")
			members := signInMany(t, svc, fm, "m1@example.com", "m2@example.com", "m3@example.com")

			rng := rand.New(rand.NewSource(seed))
			for step := 0; step < 100; step++ {
				target := members[rng.Intn(len(members))]
				wantAdmin := rng.Intn(2) == 0
				var before int
				if err := st.DB.QueryRow(`SELECT COUNT(*) FROM users WHERE role = 'admin'`).Scan(&before); err != nil {
					t.Fatal(err)
				}
				_, err := svc.SetUserRole(ctx, admin, target.ID, wantAdmin)
				if err != nil {
					if !errors.Is(err, service.ErrLastAdmin) {
						t.Fatalf("step %d: %v", step, err)
					}
					var after int
					if err := st.DB.QueryRow(`SELECT COUNT(*) FROM users WHERE role = 'admin'`).Scan(&after); err != nil {
						t.Fatal(err)
					}
					if after != before || before != 1 {
						t.Fatalf("step %d: rejected demotion changed admins %d -> %d", step, before, after)
					}
				}
				assertAdminExists(t, st)
			}
		})
	}
}

// The old OFFSET/keyset counterexample: the top row loses its votes between
// pages. Seen-id paging must neither repeat it nor drop an unseen row.
func TestTopPagingSurvivesVoteLoss(t *testing.T) {
	fm := &fakeMail{}
	svc, st := newTestServiceWithStore(t, fm)
	ctx := context.Background()
	users := signInMany(t, svc, fm, "a@example.com", "b@example.com", "c@example.com")
	var ids []int64
	for i := 0; i < 25; i++ {
		p, err := svc.CreatePost(ctx, users[i%len(users)], service.CreatePostInput{
			Title: fmt.Sprintf("Vote loss idea number %02d", i),
		})
		if err != nil {
			t.Fatal(err)
		}
		ids = append(ids, p.ID)
	}
	first, err := svc.ListPosts(ctx, nil, service.ListInput{})
	if err != nil {
		t.Fatal(err)
	}
	if first.NextCursor == "" {
		t.Fatal("expected a second page")
	}
	if _, err := st.DB.ExecContext(ctx, `UPDATE posts SET vote_count = 0 WHERE id = ?`, first.Posts[0].ID); err != nil {
		t.Fatal(err)
	}
	second, err := svc.ListPosts(ctx, nil, service.ListInput{Cursor: first.NextCursor})
	if err != nil {
		t.Fatal(err)
	}
	seen := map[int64]bool{}
	for _, p := range append(first.Posts, second.Posts...) {
		if seen[p.ID] {
			t.Fatalf("post %d repeated after vote loss", p.ID)
		}
		seen[p.ID] = true
	}
	if len(seen) != len(ids) {
		t.Fatalf("paged %d of %d posts after vote loss", len(seen), len(ids))
	}
}

// Top paging carries the ids already shown, so rows can neither repeat nor be
// skipped when votes move up or down between requests.
func TestPropertyTopPagingNeverRepeatsOrSkips(t *testing.T) {
	for seed := int64(1); seed <= 3; seed++ {
		t.Run(fmt.Sprintf("seed=%d", seed), func(t *testing.T) {
			fm := &fakeMail{}
			svc, _ := newTestServiceWithStore(t, fm)
			ctx := context.Background()
			users := signInMany(t, svc, fm, "a@example.com", "b@example.com", "c@example.com")
			var ids []int64
			for i := 0; i < 30; i++ {
				p, err := svc.CreatePost(ctx, users[i%len(users)], service.CreatePostInput{
					Title: fmt.Sprintf("Paging idea number %02d", i),
				})
				if err != nil {
					t.Fatal(err)
				}
				ids = append(ids, p.ID)
			}
			seen := map[int64]bool{}
			page, err := svc.ListPosts(ctx, nil, service.ListInput{})
			if err != nil {
				t.Fatal(err)
			}
			rng := rand.New(rand.NewSource(seed))
			pages := 0
			for {
				pages++
				if pages > 10 {
					t.Fatal("pagination did not terminate")
				}
				for _, p := range page.Posts {
					if seen[p.ID] {
						t.Fatalf("post %d repeated across pages", p.ID)
					}
					seen[p.ID] = true
				}
				if page.NextCursor == "" {
					break
				}
				// Votes move both ways between pages: the previous cursor could
				// repeat a row below the old position or skip one that overtook it.
				for range 10 {
					u := users[rng.Intn(len(users))]
					id := ids[rng.Intn(len(ids))]
					if _, err := svc.ToggleVote(ctx, u, id); err != nil {
						t.Fatal(err)
					}
				}
				page, err = svc.ListPosts(ctx, nil, service.ListInput{Cursor: page.NextCursor})
				if err != nil {
					t.Fatal(err)
				}
			}
			if len(seen) != len(ids) {
				t.Fatalf("paged %d of %d posts", len(seen), len(ids))
			}
		})
	}
}

func randomText(rng *rand.Rand, n int) string {
	const pool = "abcXYZ019 \t\n-_.!@#/\\\u00e9\u4e16\u754c"
	var b strings.Builder
	for range n {
		b.WriteRune(rune(pool[rng.Intn(len(pool))]))
	}
	return b.String()
}

// Any user text must become a valid FTS5 MATCH expression, never a syntax error.
func TestPropertyFTSQueriesAreValid(t *testing.T) {
	_, st := newTestServiceWithStore(t, &fakeMail{})
	ctx := context.Background()
	rng := rand.New(rand.NewSource(7))
	for i := 0; i < 500; i++ {
		s := randomText(rng, rng.Intn(120))
		for _, anyWord := range []bool{false, true} {
			q := store.FTSQuery(s, anyWord)
			if q == "" {
				continue
			}
			rows, err := st.DB.QueryContext(ctx, `SELECT rowid FROM posts_fts WHERE posts_fts MATCH ? LIMIT 1`, q)
			if err != nil {
				t.Fatalf("FTSQuery(%q, %v) = %q: %v", s, anyWord, q, err)
			}
			rows.Close()
		}
	}
}
