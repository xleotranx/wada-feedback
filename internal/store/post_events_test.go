package store

import (
	"context"
	"path/filepath"
	"slices"
	"testing"
)

func TestPostEventsUpgradeDoesNotInventShipTime(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "upgrade.db")
	st, err := Open(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	// Rewind to a database that has posts but has not seen the ledger yet.
	if _, err := st.DB.ExecContext(ctx, `DROP TABLE post_events`); err != nil {
		t.Fatal(err)
	}
	if _, err := st.DB.ExecContext(ctx, `DELETE FROM schema_migrations WHERE version = '00003_post_events.sql'`); err != nil {
		t.Fatal(err)
	}
	var userID int64
	if err := st.DB.QueryRowContext(ctx, `INSERT INTO users (email, name) VALUES ('legacy@example.com', 'Legacy') RETURNING id`).Scan(&userID); err != nil {
		t.Fatal(err)
	}
	var postID int64
	if err := st.DB.QueryRowContext(ctx,
		`INSERT INTO posts (author_id, title, status, status_key, created_at) VALUES (?, 'Already shipped', 'done', 'done', 1000) RETURNING id`,
		userID).Scan(&postID); err != nil {
		t.Fatal(err)
	}
	_ = st.Close()

	st, err = Open(ctx, path) // applies 00003 to the existing board
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	events, err := st.ListPostEvents(ctx, postID, 10)
	if err != nil || len(events) != 1 {
		t.Fatalf("backfilled events = %+v err=%v", events, err)
	}
	if e := events[0]; e.Kind != "created" || e.ToStatus != "" || e.ToKind != "" {
		t.Fatalf("backfilled created event claims history: %+v", e)
	}
	if durations, err := st.ShipDurations(ctx); err != nil || len(durations) != 0 {
		t.Fatalf("upgrade invented ship samples: %v err=%v", durations, err)
	}
}

func TestShipDurationsUsesRealTransitionsAndSurvivesStatusDeletion(t *testing.T) {
	st := qcOpen(t)
	ctx := context.Background()
	userID := qcUser(t, st, "author@example.com")
	postID := qcPost(t, st, userID, "shipped", "done")
	if _, err := st.DB.ExecContext(ctx, `UPDATE posts SET created_at = 1000 WHERE id = ?`, postID); err != nil {
		t.Fatal(err)
	}
	// A backfilled created event must never count, even if it says done.
	if err := st.InsertCreatedEvent(ctx, postID, userID, "done", "done"); err != nil {
		t.Fatal(err)
	}
	if got, err := st.ShipDurations(ctx); err != nil || len(got) != 0 {
		t.Fatalf("created event counted as ship: %v err=%v", got, err)
	}
	// A real status transition does.
	if err := st.InsertPostEvent(ctx, postID, userID, "status", "open", "open", "done", "done", 2000); err != nil {
		t.Fatal(err)
	}
	if got, err := st.ShipDurations(ctx); err != nil || !slices.Equal(got, []int64{1000}) {
		t.Fatalf("ship durations = %v err=%v", got, err)
	}

	// A custom Done status keeps its sample after the status row is deleted.
	if _, err := st.DB.ExecContext(ctx, `INSERT INTO statuses (slug, name, kind) VALUES ('shipped', 'Shipped', 'done')`); err != nil {
		t.Fatal(err)
	}
	custom := qcPost(t, st, userID, "custom shipped", "done")
	if _, err := st.DB.ExecContext(ctx, `UPDATE posts SET status_key = 'shipped', created_at = 1000 WHERE id = ?`, custom); err != nil {
		t.Fatal(err)
	}
	if err := st.InsertPostEvent(ctx, custom, userID, "status", "open", "open", "shipped", "done", 3000); err != nil {
		t.Fatal(err)
	}
	// Production moves posts off a deleted status before removing it.
	if _, err := st.DB.ExecContext(ctx, `UPDATE posts SET status = 'done', status_key = 'done' WHERE id = ?`, custom); err != nil {
		t.Fatal(err)
	}
	if _, err := st.DB.ExecContext(ctx, `DELETE FROM statuses WHERE slug = 'shipped'`); err != nil {
		t.Fatal(err)
	}
	got, err := st.ShipDurations(ctx)
	if err != nil || !slices.Contains(got, int64(2000)) {
		t.Fatalf("custom done sample lost: %v err=%v", got, err)
	}
}

func TestFirstResponseDurationsIgnoresClearsAndMerges(t *testing.T) {
	st := qcOpen(t)
	ctx := context.Background()
	userID := qcUser(t, st, "author@example.com")
	postID := qcPost(t, st, userID, "responded", "open")
	if _, err := st.DB.ExecContext(ctx, `UPDATE posts SET created_at = 1000 WHERE id = ?`, postID); err != nil {
		t.Fatal(err)
	}
	if err := st.InsertPostEvent(ctx, postID, userID, "response_cleared", "", "", "", "", 1500); err != nil {
		t.Fatal(err)
	}
	if err := st.InsertPostEvent(ctx, postID, userID, "response", "", "", "", "", 2000); err != nil {
		t.Fatal(err)
	}
	if err := st.InsertPostEvent(ctx, postID, userID, "response", "", "", "", "", 3000); err != nil {
		t.Fatal(err)
	}
	if got, err := st.FirstResponseDurations(ctx); err != nil || !slices.Equal(got, []int64{1000}) {
		t.Fatalf("first response durations = %v err=%v", got, err)
	}
	target := qcPost(t, st, userID, "target", "open")
	if _, err := st.DB.ExecContext(ctx, `UPDATE posts SET merged_into_id = ? WHERE id = ?`, target, postID); err != nil {
		t.Fatal(err)
	}
	if got, err := st.FirstResponseDurations(ctx); err != nil || len(got) != 0 {
		t.Fatalf("merged post counted: %v err=%v", got, err)
	}
}
