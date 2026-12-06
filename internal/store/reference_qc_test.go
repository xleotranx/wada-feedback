package store

import (
	"context"
	"fmt"
	"math/rand"
	"sort"
	"testing"
)

type qcPostState struct {
	id, votes, createdAt int64
	status, statusKey    string
	category             int64 // 0 = none
	mergedInto           int64 // 0 = none
}

// TestQCListPostsAgainstReference compares ListPosts filters and ordering to a
// simple in-memory reference for random input.
func TestQCListPostsAgainstReference(t *testing.T) {
	st := qcOpen(t)
	ctx := context.Background()
	rng := rand.New(rand.NewSource(7))
	uid := qcUser(t, st, "author@example.com")
	voter := qcUser(t, st, "voter@example.com")
	cats := map[int64]string{}
	rows, err := st.DB.QueryContext(ctx, `SELECT id, slug FROM categories`)
	if err != nil {
		t.Fatal(err)
	}
	for rows.Next() {
		var id int64
		var slug string
		if err := rows.Scan(&id, &slug); err != nil {
			t.Fatal(err)
		}
		cats[id] = slug
	}
	rows.Close()

	kinds := []string{"open", "planned", "in_progress", "done", "declined"}
	var posts []qcPostState
	for i := 0; i < 60; i++ {
		status := kinds[rng.Intn(len(kinds))]
		statusKey := status
		cat := int64(0)
		if rng.Intn(3) == 0 {
			for id := range cats {
				cat = id
				break
			}
		}
		var catArg any
		if cat != 0 {
			catArg = cat
		}
		var id int64
		if err := st.DB.QueryRowContext(ctx,
			`INSERT INTO posts (author_id, title, body, status, status_key, category_id, vote_count) VALUES (?, ?, '', ?, ?, ?, ?) RETURNING id`,
			uid, fmt.Sprintf("post %02d", i), status, statusKey, catArg, rng.Intn(6)).Scan(&id); err != nil {
			t.Fatal(err)
		}
		if rng.Intn(2) == 0 {
			if _, err := st.DB.ExecContext(ctx, `INSERT INTO votes (post_id, user_id) VALUES (?, ?)`, id, voter); err != nil {
				t.Fatal(err)
			}
		}
		posts = append(posts, qcPostState{id: id, status: status, statusKey: statusKey, category: cat})
	}
	// Merge every fifth post into an earlier unmerged post.
	for i := 5; i < len(posts); i += 5 {
		target := posts[i-5]
		if target.mergedInto != 0 {
			continue
		}
		if _, err := st.DB.ExecContext(ctx, `UPDATE posts SET merged_into_id = ? WHERE id = ?`, target.id, posts[i].id); err != nil {
			t.Fatal(err)
		}
		posts[i].mergedInto = target.id
	}

	// Pull the stored counters back (vote counts may have been pre-set).
	for i := range posts {
		if err := st.DB.QueryRowContext(ctx, `SELECT vote_count, created_at FROM posts WHERE id = ?`, posts[i].id).Scan(&posts[i].votes, &posts[i].createdAt); err != nil {
			t.Fatal(err)
		}
	}

	expected := func(limit int, statusKey, kind, cat string, afterCreated, afterID int64, sortOrder string) []int64 {
		var out []qcPostState
		for _, p := range posts {
			if p.mergedInto != 0 {
				continue
			}
			if statusKey != "" && p.statusKey != statusKey {
				continue
			}
			if kind != "" && p.status != kind {
				continue
			}
			if cat != "" && cats[p.category] != cat {
				continue
			}
			if sortOrder == "new" && afterID > 0 &&
				(p.createdAt > afterCreated || (p.createdAt == afterCreated && p.id >= afterID)) {
				continue
			}
			out = append(out, p)
		}
		switch sortOrder {
		case "new":
			sort.Slice(out, func(i, j int) bool {
				if out[i].createdAt != out[j].createdAt {
					return out[i].createdAt > out[j].createdAt
				}
				return out[i].id > out[j].id
			})
		default:
			sort.Slice(out, func(i, j int) bool {
				if out[i].votes != out[j].votes {
					return out[i].votes > out[j].votes
				}
				return out[i].id > out[j].id
			})
		}
		if len(out) > limit {
			out = out[:limit]
		}
		ids := make([]int64, len(out))
		for i, p := range out {
			ids[i] = p.id
		}
		return ids
	}

	check := func(name string, params ListParams, want []int64) {
		t.Helper()
		gotRows, err := st.ListPosts(ctx, params)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		got := make([]int64, len(gotRows))
		for i, p := range gotRows {
			got[i] = p.ID
		}
		if fmt.Sprint(got) != fmt.Sprint(want) {
			t.Fatalf("%s:\n got %v\nwant %v", name, got, want)
		}
	}

	for i := 0; i < 20; i++ {
		limit := rng.Intn(10) + 1
		statusKey := ""
		if i%3 == 0 {
			statusKey = kinds[rng.Intn(len(kinds))]
		}
		kind := ""
		if i%4 == 0 {
			kind = kinds[rng.Intn(len(kinds))]
		}
		cat := ""
		if i%5 == 0 {
			for _, slug := range cats {
				cat = slug
				break
			}
		}
		params := ListParams{Sort: "top", Limit: limit}
		if statusKey != "" {
			params.StatusKeys = []string{statusKey}
		}
		if kind != "" {
			params.StatusKinds = []string{kind}
		}
		params.CategorySlug = cat
		check(fmt.Sprintf("top-%d", i), params, expected(limit, statusKey, kind, cat, 0, 0, "top"))

		cursor := posts[rng.Intn(len(posts))]
		newParams := ListParams{
			Sort: "new", Limit: limit,
			AfterCreatedAt: cursor.createdAt, AfterID: cursor.id,
			CategorySlug: cat,
		}
		if statusKey != "" {
			newParams.StatusKeys = []string{statusKey}
		}
		check(fmt.Sprintf("new-%d", i), newParams, expected(limit, statusKey, "", cat, cursor.createdAt, cursor.id, "new"))
	}
}
