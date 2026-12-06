package main

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"wada-feedback/internal/store"
)

func openSeedStore(t *testing.T) *store.Store {
	t.Helper()
	st, err := store.Open(context.Background(), ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	return st
}

func countRows(t *testing.T, st *store.Store, table string) int {
	t.Helper()
	var n int
	if err := st.DB.QueryRow(`SELECT COUNT(*) FROM ` + table).Scan(&n); err != nil {
		t.Fatalf("count %s: %v", table, err)
	}
	return n
}

func TestSeedIsDevOnlyAndIdempotent(t *testing.T) {
	t.Setenv("ENV", "dev")
	ctx := context.Background()
	st := openSeedStore(t)

	if err := seedEnv(ctx, st, "prod"); err == nil {
		t.Fatal("seed must refuse to run with ENV=prod")
	}
	if got := countRows(t, st, "posts"); got != 0 {
		t.Fatalf("prod seed wrote %d posts", got)
	}

	if err := seed(ctx, st); err != nil {
		t.Fatal(err)
	}
	if got := countRows(t, st, "users"); got != 6 {
		t.Fatalf("users = %d, want 6", got)
	}
	if got := countRows(t, st, "posts"); got != 8 {
		t.Fatalf("posts = %d, want 8", got)
	}
	if got := countRows(t, st, "comments"); got != 5 {
		t.Fatalf("comments = %d, want 5", got)
	}
	if got := countRows(t, st, "votes"); got != 25 {
		t.Fatalf("votes = %d, want 25", got)
	}
	var mismatched int
	if err := st.DB.QueryRow(`SELECT COUNT(*) FROM posts
		WHERE comment_count != (SELECT COUNT(*) FROM comments c WHERE c.post_id = posts.id)
		   OR vote_count != (SELECT COUNT(*) FROM votes v WHERE v.post_id = posts.id)`).Scan(&mismatched); err != nil {
		t.Fatal(err)
	}
	if mismatched != 0 {
		t.Fatalf("%d posts have stale counters", mismatched)
	}

	// A second run skips the populated database.
	if err := seed(ctx, st); err != nil {
		t.Fatal(err)
	}
	if got := countRows(t, st, "posts"); got != 8 {
		t.Fatalf("second seed added posts: %d", got)
	}

	// If the board was emptied but demo users remain, seeding must reuse them
	// instead of failing on the unique email constraint.
	if _, err := st.DB.Exec(`DELETE FROM posts`); err != nil {
		t.Fatal(err)
	}
	if err := seed(ctx, st); err != nil {
		t.Fatalf("reseeding after clearing posts: %v", err)
	}
	if got := countRows(t, st, "posts"); got != 8 {
		t.Fatalf("posts after reseed = %d, want 8", got)
	}
	if got := countRows(t, st, "users"); got != 6 {
		t.Fatalf("users after reseed = %d, want 6", got)
	}
}

func TestSeedRefusesProdFromEnv(t *testing.T) {
	t.Setenv("ENV", "prod")
	st := openSeedStore(t)
	if err := seed(context.Background(), st); err == nil {
		t.Fatal("seed must refuse when ENV=prod")
	}
	if got := countRows(t, st, "posts"); got != 0 {
		t.Fatalf("prod seed wrote %d posts", got)
	}
}

func TestEnsureUploadsDir(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "uploads")
	if err := ensureUploadsDir(dir); err != nil {
		t.Fatal(err)
	}
	f, err := os.CreateTemp(dir, "probe-*")
	if err != nil {
		t.Fatalf("uploads dir is not usable: %v", err)
	}
	_ = f.Close()

	blocker := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(blocker, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := ensureUploadsDir(blocker); err == nil {
		t.Fatal("a file in place of the uploads directory should fail")
	}
}
