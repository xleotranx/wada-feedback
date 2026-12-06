package store

import (
	"context"
	"strings"
	"testing"
)

func TestQCLongToken(t *testing.T) {
	st := qcOpen(t)
	ctx := context.Background()
	uid := qcUser(t, st, "a@example.com")
	qcPost(t, st, uid, "hello world", "open")
	for _, n := range []int{100, 1000, 33000, 100000, 500000} {
		q := strings.Repeat("a", n)
		if _, err := st.ListPosts(ctx, ListParams{Query: q, Limit: 20}); err != nil {
			t.Errorf("ListPosts len=%d: %v", n, err)
		}
		if _, err := st.SimilarPosts(ctx, q, 5, 0); err != nil {
			t.Errorf("SimilarPosts len=%d: %v", n, err)
		}
	}
}

// TestQCFTSIntegrity walks the write paths and asks FTS5 to verify the index
// against the external content table.
func TestQCFTSIntegrity(t *testing.T) {
	st := qcOpen(t)
	ctx := context.Background()
	uid := qcUser(t, st, "a@example.com")
	check := func(stage string) {
		t.Helper()
		if _, err := st.DB.ExecContext(ctx, `INSERT INTO posts_fts (posts_fts) VALUES ('integrity-check')`); err != nil {
			t.Fatalf("%s: fts integrity: %v", stage, err)
		}
	}
	check("empty")
	a := qcPost(t, st, uid, "alpha beta", "open")
	b := qcPost(t, st, uid, "gamma delta", "open")
	check("insert")
	if _, err := st.DB.ExecContext(ctx, `UPDATE posts SET title = 'epsilon', body = 'zeta' WHERE id = ?`, a); err != nil {
		t.Fatal(err)
	}
	check("update")
	if _, err := st.DB.ExecContext(ctx, `UPDATE posts SET merged_into_id = ? WHERE id = ?`, b, a); err != nil {
		t.Fatal(err)
	}
	check("merge")
	if _, err := st.DB.ExecContext(ctx, `DELETE FROM posts WHERE id = ?`, a); err != nil {
		t.Fatal(err)
	}
	check("delete source")
	if _, err := st.DB.ExecContext(ctx, `DELETE FROM posts WHERE id = ?`, b); err != nil {
		t.Fatal(err)
	}
	check("delete target")
}

// TestQCFTSRandomInput fuzzes the query sanitizer with arbitrary runes.
func TestQCFTSRandomInput(t *testing.T) {
	st := qcOpen(t)
	ctx := context.Background()
	uid := qcUser(t, st, "a@example.com")
	qcPost(t, st, uid, "some ordinary text", "open")
	seed := uint64(1)
	next := func() uint64 { seed = seed*6364136223846793005 + 1442695040888963407; return seed }
	alphabet := []rune("\"'*()[]{}:^~\\-/+,.?!&|%_=#$@`\t\n aeiouythNGNearANDORNOT0123456789é日本")
	for i := 0; i < 500; i++ {
		n := int(next()%80) + 1
		var b []rune
		for j := 0; j < n; j++ {
			b = append(b, alphabet[int(next()%uint64(len(alphabet)))])
		}
		q := string(b)
		if _, err := st.ListPosts(ctx, ListParams{Query: q, Limit: 5}); err != nil {
			t.Fatalf("ListPosts(%q): %v", q, err)
		}
		if _, err := st.SimilarPosts(ctx, q, 5, 0); err != nil {
			t.Fatalf("SimilarPosts(%q): %v", q, err)
		}
	}
}

// TestQCFTSBinaryInput feeds invalid UTF-8 and NULs through the sanitizer.
func TestQCFTSBinaryInput(t *testing.T) {
	st := qcOpen(t)
	ctx := context.Background()
	uid := qcUser(t, st, "a@example.com")
	qcPost(t, st, uid, "binary safe", "open")
	for _, q := range []string{"\x00", "a\x00b", string([]byte{0xff, 0xfe}), string([]byte{'a', 0xff, 'b'}), "\xff*\"("} {
		if _, err := st.ListPosts(ctx, ListParams{Query: q, Limit: 5}); err != nil {
			t.Fatalf("ListPosts(%q): %v", q, err)
		}
		if _, err := st.SimilarPosts(ctx, q, 5, 0); err != nil {
			t.Fatalf("SimilarPosts(%q): %v", q, err)
		}
	}
}

// TestQCFTSRowIDReuse checks a deleted post's rowid can be reused cleanly.
func TestQCFTSRowIDReuse(t *testing.T) {
	st := qcOpen(t)
	ctx := context.Background()
	uid := qcUser(t, st, "a@example.com")
	first := qcPost(t, st, uid, "old title marker", "open")
	if _, err := st.DB.ExecContext(ctx, `DELETE FROM posts WHERE id = ?`, first); err != nil {
		t.Fatal(err)
	}
	var reused int64
	if err := st.DB.QueryRowContext(ctx,
		`INSERT INTO posts (author_id, title) VALUES (?, 'new title marker') RETURNING id`, uid).Scan(&reused); err != nil {
		t.Fatal(err)
	}
	if reused != first {
		t.Skipf("id was not reused (%d -> %d)", first, reused)
	}
	var oldCount, newCount int64
	if err := st.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM posts_fts WHERE posts_fts MATCH 'old'`).Scan(&oldCount); err != nil {
		t.Fatal(err)
	}
	if err := st.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM posts_fts WHERE posts_fts MATCH 'new'`).Scan(&newCount); err != nil {
		t.Fatal(err)
	}
	if oldCount != 0 || newCount != 1 {
		t.Fatalf("after rowid reuse old=%d new=%d, want 0/1", oldCount, newCount)
	}
}
