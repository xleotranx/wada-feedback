package store

import (
	"context"
	"sort"
	"testing"
	"time"
)

func TestTriageCursorPagesAllBuckets(t *testing.T) {
	st, err := Open(context.Background(), ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	ctx := context.Background()

	if _, err := st.DB.ExecContext(ctx, `INSERT INTO users (email) VALUES ('pager@example.com')`); err != nil {
		t.Fatal(err)
	}
	var userID int64
	if err := st.DB.QueryRowContext(ctx, `SELECT id FROM users WHERE email = 'pager@example.com'`).Scan(&userID); err != nil {
		t.Fatal(err)
	}

	now := time.Now().Unix()
	day := int64(24 * 60 * 60)
	newIDs := make([]int64, 0, 30)
	replyIDs := make([]int64, 0, 30)
	staleIDs := make([]int64, 0, 30)
	readyIDs := make([]int64, 0, 30)
	updated := map[int64]int64{}

	insert := func(title, status string, comments int, at int64) int64 {
		t.Helper()
		var id int64
		if err := st.DB.QueryRowContext(ctx,
			`INSERT INTO posts (author_id, title, body, status, comment_count, updated_at, created_at)
			 VALUES (?, ?, '', ?, ?, ?, ?) RETURNING id`,
			userID, title, status, comments, at, at,
		).Scan(&id); err != nil {
			t.Fatal(err)
		}
		updated[id] = at
		return id
	}

	for i := 0; i < 30; i++ {
		newIDs = append(newIDs, insert("New", "open", 0, now))
		replyIDs = append(replyIDs, insert("Reply", "open", 1, now))
		staleIDs = append(staleIDs, insert("Stale", "planned", 0, now-30*day-int64(i/2)*day))
		readyIDs = append(readyIDs, insert("Ready", "done", 0, now-int64(i/2)*3600))
	}

	params := TriageParams{ViewerID: userID, StaleBefore: now - 14*day, Limit: 25}
	first, err := st.Triage(ctx, params)
	if err != nil {
		t.Fatal(err)
	}
	if first.NewCount != 30 || first.NeedsReplyCount != 30 || first.StaleCount != 30 || first.ReadyCount != 30 {
		t.Fatalf("counts: %d %d %d %d", first.NewCount, first.NeedsReplyCount, first.StaleCount, first.ReadyCount)
	}
	if len(first.New) != 25 || len(first.NeedsReply) != 25 || len(first.Stale) != 25 || len(first.Ready) != 25 {
		t.Fatalf("first page lengths: %d %d %d %d", len(first.New), len(first.NeedsReply), len(first.Stale), len(first.Ready))
	}
	if first.NewNext == nil || first.NeedsReplyNext == nil || first.StaleNext == nil || first.ReadyNext == nil {
		t.Fatal("first page should expose a cursor for every bucket")
	}

	second, err := st.Triage(ctx, TriageParams{
		ViewerID:        userID,
		StaleBefore:     now - 14*day,
		Limit:           25,
		NewAfter:        first.NewNext,
		NeedsReplyAfter: first.NeedsReplyNext,
		StaleAfter:      first.StaleNext,
		ReadyAfter:      first.ReadyNext,
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(second.New) != 5 || len(second.NeedsReply) != 5 || len(second.Stale) != 5 || len(second.Ready) != 5 {
		t.Fatalf("second page lengths: %d %d %d %d", len(second.New), len(second.NeedsReply), len(second.Stale), len(second.Ready))
	}
	if second.NewNext != nil || second.NeedsReplyNext != nil || second.StaleNext != nil || second.ReadyNext != nil {
		t.Fatal("last page should not expose a cursor")
	}

	check := func(label string, a, b []PostSummary, want []int64) {
		t.Helper()
		got := make([]int64, 0, len(a)+len(b))
		for _, post := range append(a, b...) {
			got = append(got, post.ID)
		}
		if len(got) != 30 {
			t.Fatalf("%s: got %d ids, want 30", label, len(got))
		}
		for i := range got {
			if got[i] != want[i] {
				t.Fatalf("%s order at %d: got %d, want %d", label, i, got[i], want[i])
			}
		}
	}

	desc := func(ids []int64) []int64 {
		out := append([]int64(nil), ids...)
		sort.Slice(out, func(i, j int) bool { return out[i] > out[j] })
		return out
	}
	check("new", first.New, second.New, desc(newIDs))
	check("needsReply", first.NeedsReply, second.NeedsReply, desc(replyIDs))

	staleWant := append([]int64(nil), staleIDs...)
	sort.Slice(staleWant, func(i, j int) bool {
		if updated[staleWant[i]] == updated[staleWant[j]] {
			return staleWant[i] < staleWant[j]
		}
		return updated[staleWant[i]] < updated[staleWant[j]]
	})
	check("stale", first.Stale, second.Stale, staleWant)

	readyWant := append([]int64(nil), readyIDs...)
	sort.Slice(readyWant, func(i, j int) bool {
		if updated[readyWant[i]] == updated[readyWant[j]] {
			return readyWant[i] > readyWant[j]
		}
		return updated[readyWant[i]] > updated[readyWant[j]]
	})
	check("ready", first.Ready, second.Ready, readyWant)
}

// A bucket with exactly limit rows is complete; it must not offer a cursor
// that leads to an empty page.
func TestTriageExactPageDoesNotAdvertiseMore(t *testing.T) {
	st, err := Open(context.Background(), ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	ctx := context.Background()
	var userID int64
	if err := st.DB.QueryRowContext(ctx, `INSERT INTO users (email) VALUES ('exact@example.com') RETURNING id`).Scan(&userID); err != nil {
		t.Fatal(err)
	}
	insert := func(n int) {
		t.Helper()
		for i := 0; i < n; i++ {
			if _, err := st.DB.ExecContext(ctx,
				`INSERT INTO posts (author_id, title, status, response, comment_count) VALUES (?, 'Exact', 'open', '', 0)`,
				userID); err != nil {
				t.Fatal(err)
			}
		}
	}
	params := TriageParams{ViewerID: userID, StaleBefore: time.Now().Unix(), Limit: 25}

	insert(25)
	page, err := st.Triage(ctx, params)
	if err != nil {
		t.Fatal(err)
	}
	if len(page.New) != 25 {
		t.Fatalf("new = %d, want 25", len(page.New))
	}
	if page.NewNext != nil || page.NeedsReplyNext != nil || page.StaleNext != nil || page.ReadyNext != nil {
		t.Fatal("exact-size page advertised another page")
	}

	insert(1)
	page, err = st.Triage(ctx, params)
	if err != nil {
		t.Fatal(err)
	}
	if page.NewNext == nil {
		t.Fatal("26 rows should advertise a second page")
	}
}
