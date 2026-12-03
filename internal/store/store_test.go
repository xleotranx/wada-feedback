package store

import (
	"context"
	"testing"
)

func TestFlattenMergeChains(t *testing.T) {
	st, err := Open(context.Background(), ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	ctx := context.Background()

	if _, err := st.DB.ExecContext(ctx, `INSERT INTO users (email) VALUES ('a@example.com')`); err != nil {
		t.Fatal(err)
	}
	var a, b, c int64
	for _, dst := range []*int64{&a, &b, &c} {
		if err := st.DB.QueryRowContext(ctx,
			`INSERT INTO posts (author_id, title) VALUES (1, 'chain idea') RETURNING id`).Scan(dst); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := st.DB.ExecContext(ctx, `UPDATE posts SET merged_into_id = ? WHERE id = ?`, b, a); err != nil {
		t.Fatal(err)
	}
	if _, err := st.DB.ExecContext(ctx, `UPDATE posts SET merged_into_id = ? WHERE id = ?`, c, b); err != nil {
		t.Fatal(err)
	}

	if err := flattenMergeChains(ctx, st.DB); err != nil {
		t.Fatal(err)
	}
	for _, id := range []int64{a, b} {
		var target int64
		if err := st.DB.QueryRowContext(ctx, `SELECT merged_into_id FROM posts WHERE id = ?`, id).Scan(&target); err != nil {
			t.Fatal(err)
		}
		if target != c {
			t.Fatalf("post %d points at %d, want final target %d", id, target, c)
		}
	}
}

func TestHotIndexesExist(t *testing.T) {
	st, err := Open(context.Background(), ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()

	want := map[string]bool{
		"posts_votes":           false,
		"posts_status_votes_id": false,
		"posts_status_updated":  false,
		"posts_updated":         false,
	}
	rows, err := st.DB.Query(`SELECT name FROM sqlite_master WHERE type = 'index' AND tbl_name = 'posts'`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			t.Fatal(err)
		}
		if name == "posts_status_votes" {
			t.Fatal("superseded index posts_status_votes still exists")
		}
		if _, ok := want[name]; ok {
			want[name] = true
		}
	}
	for name, seen := range want {
		if !seen {
			t.Fatalf("expected index %q", name)
		}
	}
}
