package store

import (
	"context"
	"database/sql"
	"fmt"
	"path/filepath"
	"sync"
	"testing"

	"wada-feedback/internal/store/db"
)

func qcOpen(t *testing.T) *Store {
	t.Helper()
	st, err := Open(context.Background(), ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	return st
}

func qcUser(t *testing.T, st *Store, email string) int64 {
	t.Helper()
	var id int64
	if err := st.DB.QueryRowContext(context.Background(),
		`INSERT INTO users (email, name) VALUES (?, ?) RETURNING id`, email, email).Scan(&id); err != nil {
		t.Fatal(err)
	}
	return id
}

func qcPost(t *testing.T, st *Store, authorID int64, title string, status string) int64 {
	t.Helper()
	var id int64
	if err := st.DB.QueryRowContext(context.Background(),
		`INSERT INTO posts (author_id, title, status, status_key) VALUES (?, ?, ?, ?) RETURNING id`,
		authorID, title, status, status).Scan(&id); err != nil {
		t.Fatal(err)
	}
	return id
}

// TestQCStatusCountsExcludeMerged checks the status chip count matches the board
// list, which hides merged duplicates.
func TestQCStatusCountsExcludeMerged(t *testing.T) {
	st := qcOpen(t)
	ctx := context.Background()
	uid := qcUser(t, st, "a@example.com")
	target := qcPost(t, st, uid, "target idea", "open")
	source := qcPost(t, st, uid, "duplicate idea", "open")
	if _, err := st.DB.ExecContext(ctx, `UPDATE posts SET merged_into_id = ? WHERE id = ?`, target, source); err != nil {
		t.Fatal(err)
	}

	rows, err := st.ListStatuses(ctx)
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range rows {
		if r.Slug == "open" && r.PostCount != 1 {
			t.Fatalf("open post count = %d, want 1 (merged duplicate excluded)", r.PostCount)
		}
	}
	got, err := st.CountStatusPosts(ctx, qcNullString("open"))
	if err != nil {
		t.Fatal(err)
	}
	if got != 1 {
		t.Fatalf("CountStatusPosts = %d, want 1", got)
	}
}

func qcNullString(s string) sql.NullString { return sql.NullString{String: s, Valid: true} }

// TestQCFTSHostileQueries feeds FTS5 operator soup through the real queries.
func TestQCFTSHostileQueries(t *testing.T) {
	st := qcOpen(t)
	ctx := context.Background()
	uid := qcUser(t, st, "a@example.com")
	qcPost(t, st, uid, "Export reports for customers", "open")

	inputs := []string{
		`"`, `"unclosed`, `*`, `**`, `NEAR(`, `NEAR(a b)`, `AND`, `OR`, `NOT`,
		`a AND b`, `(`, `)`, `^`, `:`, `-`, `+`, `{}`, `[]`, `body:title`, `title:foo`,
		`' OR 1=1 --`, `\`, `%`, `_`, `café`, `日本語`, `İstanbul`, `a b c d e f g h i j k l m n o`,
		"line\nbreak", "\x00nul", "a" + string(make([]byte, 100)),
	}
	for _, in := range inputs {
		if _, err := st.ListPosts(ctx, ListParams{Query: in, Limit: 20, Sort: "top"}); err != nil {
			t.Errorf("ListPosts Query=%q: %v", in, err)
		}
		if _, err := st.SimilarPosts(ctx, in, 5, 0); err != nil {
			t.Errorf("SimilarPosts query=%q: %v", in, err)
		}
	}
}

// TestQCFTSIndexSync verifies triggers keep the external-content index in step.
func TestQCFTSIndexSync(t *testing.T) {
	st := qcOpen(t)
	ctx := context.Background()
	uid := qcUser(t, st, "a@example.com")
	id := qcPost(t, st, uid, "Orange bicycles", "open")
	if _, err := st.DB.ExecContext(ctx, `UPDATE posts SET body = 'green wheels' WHERE id = ?`, id); err != nil {
		t.Fatal(err)
	}
	search := func(q string) int64 {
		t.Helper()
		var n int64
		if err := st.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM posts_fts WHERE posts_fts MATCH ?`, FTSQuery(q, false)).Scan(&n); err != nil {
			t.Fatalf("match %q: %v", q, err)
		}
		return n
	}
	if n := search("orange"); n != 1 {
		t.Fatalf("orange matches = %d, want 1", n)
	}
	if n := search("green"); n != 1 {
		t.Fatalf("green matches = %d, want 1", n)
	}
	if _, err := st.DB.ExecContext(ctx, `UPDATE posts SET title = 'Purple bicycles' WHERE id = ?`, id); err != nil {
		t.Fatal(err)
	}
	if n := search("orange"); n != 0 {
		t.Fatalf("orange matches after rename = %d, want 0", n)
	}
	if n := search("purple"); n != 1 {
		t.Fatalf("purple matches = %d, want 1", n)
	}
	if _, err := st.DB.ExecContext(ctx, `DELETE FROM posts WHERE id = ?`, id); err != nil {
		t.Fatal(err)
	}
	var ftsRows int64
	if err := st.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM posts_fts`).Scan(&ftsRows); err != nil {
		t.Fatal(err)
	}
	if ftsRows != 0 {
		t.Fatalf("posts_fts rows after delete = %d, want 0", ftsRows)
	}
	if n := search("purple"); n != 0 {
		t.Fatalf("purple matches after delete = %d, want 0", n)
	}
}

// TestQCFTSIndexSurvivesCascadeDelete removes the author, cascading to posts.
func TestQCFTSIndexSurvivesCascadeDelete(t *testing.T) {
	st := qcOpen(t)
	ctx := context.Background()
	uid := qcUser(t, st, "a@example.com")
	qcPost(t, st, uid, "Cascade target", "open")
	if _, err := st.DB.ExecContext(ctx, `DELETE FROM users WHERE id = ?`, uid); err != nil {
		t.Fatalf("cascade delete: %v", err)
	}
	var n int64
	if err := st.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM posts_fts`).Scan(&n); err != nil {
		t.Fatalf("fts read after cascade: %v", err)
	}
	if n != 0 {
		t.Fatalf("posts_fts rows after cascade = %d, want 0", n)
	}
}

// TestQCForeignKeysEnforced proves the pragma applies on the pooled connection.
func TestQCForeignKeysEnforced(t *testing.T) {
	st := qcOpen(t)
	ctx := context.Background()
	if _, err := st.DB.ExecContext(ctx, `INSERT INTO posts (author_id, title) VALUES (9999, 'ghost')`); err == nil {
		t.Fatal("insert with missing author_id should fail")
	}
}

// TestQCMigrationsIdempotent reopens the same file and checks schema bookkeeping.
func TestQCMigrationsIdempotent(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "qc.db")
	for i := 0; i < 3; i++ {
		st, err := Open(ctx, path)
		if err != nil {
			t.Fatalf("open #%d: %v", i+1, err)
		}
		var n int
		if err := st.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM schema_migrations`).Scan(&n); err != nil {
			t.Fatal(err)
		}
		if n < 12 {
			t.Fatalf("open #%d: migrations = %d, want at least 12", i+1, n)
		}
		_ = st.Close()
	}
}

// TestQCConcurrentOpen checks two processes starting on one file do not trip
// over the migration bookkeeping.
func TestQCConcurrentOpen(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "qc-concurrent.db")
	const n = 4
	var wg sync.WaitGroup
	errs := make(chan error, n)
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			st, err := Open(ctx, path)
			if err != nil {
				errs <- err
				return
			}
			_ = st.Close()
		}()
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		t.Errorf("concurrent open: %v", err)
	}
}

// TestQCConcurrentWrites ensures the pool settings serialize writers cleanly.
func TestQCConcurrentWrites(t *testing.T) {
	st := qcOpen(t)
	ctx := context.Background()
	uid := qcUser(t, st, "writer@example.com")
	const workers = 16
	var wg sync.WaitGroup
	errs := make(chan error, workers)
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			err := st.Tx(ctx, func(q *db.Queries) error {
				_, err := q.CreatePost(ctx, db.CreatePostParams{
					AuthorID: uid, Title: fmt.Sprintf("idea %d", i), Status: "open", StatusKey: qcNullString("open"),
				})
				return err
			})
			if err != nil {
				errs <- err
			}
		}(i)
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		t.Errorf("concurrent write: %v", err)
	}
}

// TestQCListPostsPaging walks sort=top with vote ties and overlapping votes.
func TestQCListPostsPaging(t *testing.T) {
	st := qcOpen(t)
	ctx := context.Background()
	uid := qcUser(t, st, "a@example.com")
	ids := make([]int64, 0, 25)
	for i := 0; i < 25; i++ {
		var id int64
		if err := st.DB.QueryRowContext(ctx,
			`INSERT INTO posts (author_id, title, vote_count) VALUES (?, ?, ?) RETURNING id`,
			uid, fmt.Sprintf("idea %02d", i), i/5).Scan(&id); err != nil {
			t.Fatal(err)
		}
		ids = append(ids, id)
	}

	seen := map[int64]bool{}
	var cursor []int64
	for page := 0; page < 5; page++ {
		rows, err := st.ListPosts(ctx, ListParams{Sort: "top", Limit: 6, ExcludeIDs: cursor})
		if err != nil {
			t.Fatal(err)
		}
		if len(rows) == 0 {
			break
		}
		for _, row := range rows {
			if seen[row.ID] {
				t.Fatalf("post %d repeated across pages", row.ID)
			}
			seen[row.ID] = true
			cursor = append(cursor, row.ID)
		}
	}
	if len(seen) != len(ids) {
		t.Fatalf("paged %d posts, want %d", len(seen), len(ids))
	}

	// sort=new uses a (created_at, id) keyset cursor.
	var afterCreated, afterID int64
	got := 0
	for {
		params := ListParams{Sort: "new", Limit: 7, AfterCreatedAt: afterCreated, AfterID: afterID}
		rows, err := st.ListPosts(ctx, params)
		if err != nil {
			t.Fatal(err)
		}
		if len(rows) == 0 {
			break
		}
		for _, row := range rows {
			if afterID != 0 && (row.CreatedAt > afterCreated || (row.CreatedAt == afterCreated && row.ID >= afterID)) {
				t.Fatalf("new page returned (%d,%d) after cursor (%d,%d)", row.CreatedAt, row.ID, afterCreated, afterID)
			}
			afterCreated, afterID = row.CreatedAt, row.ID
			got++
		}
		if len(rows) < params.Limit {
			break
		}
	}
	if got != len(ids) {
		t.Fatalf("new paged %d posts, want %d", got, len(ids))
	}
}

// TestQCListPostsFilters checks filter SQL and hostile strings.
func TestQCListPostsFilters(t *testing.T) {
	st := qcOpen(t)
	ctx := context.Background()
	uid := qcUser(t, st, "a@example.com")
	var bugID int64
	if err := st.DB.QueryRowContext(ctx, `SELECT id FROM categories WHERE slug = 'bug'`).Scan(&bugID); err != nil {
		t.Fatal(err)
	}
	insert := func(title, status, slug string, cat *int64, votes int) int64 {
		t.Helper()
		var id int64
		if err := st.DB.QueryRowContext(ctx,
			`INSERT INTO posts (author_id, title, status, status_key, category_id, vote_count) VALUES (?, ?, ?, ?, ?, ?) RETURNING id`,
			uid, title, status, slug, cat, votes).Scan(&id); err != nil {
			t.Fatal(err)
		}
		return id
	}
	insert("open bug", "open", "open", &bugID, 3)
	insert("planned idea", "planned", "planned", nil, 2)
	insert("done idea", "done", "done", nil, 1)
	insert("declined idea", "declined", "declined", nil, 0)

	cases := []struct {
		name  string
		param ListParams
		want  int
	}{
		{"all", ListParams{Sort: "top", Limit: 20}, 4},
		{"kind", ListParams{Sort: "top", StatusKinds: []string{"done", "declined"}, Limit: 20}, 2},
		{"status", ListParams{Sort: "top", StatusKeys: []string{"planned"}, Limit: 20}, 1},
		{"category", ListParams{Sort: "top", CategorySlug: "bug", Limit: 20}, 1},
		{"category missing", ListParams{Sort: "top", CategorySlug: "nope", Limit: 20}, 0},
		{"category injection", ListParams{Sort: "top", CategorySlug: "' OR 1=1 --", Limit: 20}, 0},
		{"sort injection", ListParams{Sort: "top; DROP TABLE posts", Limit: 20}, 4},
	}
	for _, tc := range cases {
		rows, err := st.ListPosts(ctx, tc.param)
		if err != nil {
			t.Fatalf("%s: %v", tc.name, err)
		}
		if len(rows) != tc.want {
			t.Fatalf("%s: got %d rows, want %d", tc.name, len(rows), tc.want)
		}
	}
}

// TestQCTxRollback verifies a failing callback leaves no partial write.
func TestQCTxRollback(t *testing.T) {
	st := qcOpen(t)
	ctx := context.Background()
	uid := qcUser(t, st, "a@example.com")
	wantErr := fmt.Errorf("boom")
	err := st.Tx(ctx, func(q *db.Queries) error {
		if _, err := q.CreatePost(ctx, db.CreatePostParams{
			AuthorID: uid, Title: "doomed", Status: "open", StatusKey: qcNullString("open"),
		}); err != nil {
			return err
		}
		return wantErr
	})
	if err != wantErr {
		t.Fatalf("Tx error = %v, want %v", err, wantErr)
	}
	var n int
	if err := st.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM posts`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 0 {
		t.Fatalf("posts after rollback = %d, want 0", n)
	}
}

// TestQCListVotedPostsFoldsMerged ensures activity never shows a hidden duplicate.
func TestQCListVotedPostsFoldsMerged(t *testing.T) {
	st := qcOpen(t)
	ctx := context.Background()
	uid := qcUser(t, st, "a@example.com")
	target := qcPost(t, st, uid, "target idea", "open")
	source := qcPost(t, st, uid, "source idea", "open")
	if _, err := st.DB.ExecContext(ctx, `INSERT INTO votes (post_id, user_id) VALUES (?, ?)`, source, uid); err != nil {
		t.Fatal(err)
	}
	// MergePost copies the source vote to the surviving post.
	if _, err := st.DB.ExecContext(ctx,
		`INSERT OR IGNORE INTO votes (post_id, user_id, created_at) SELECT ?, user_id, created_at FROM votes WHERE post_id = ?`,
		target, source); err != nil {
		t.Fatal(err)
	}
	if _, err := st.DB.ExecContext(ctx, `UPDATE posts SET merged_into_id = ? WHERE id = ?`, target, source); err != nil {
		t.Fatal(err)
	}
	rows, err := st.ListVotedPosts(ctx, uid, 50)
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 1 || rows[0].ID != target {
		t.Fatalf("voted activity = %+v, want only target %d", rows, target)
	}
}

// TestQCEmailUniqueIsCaseInsensitive proves the NOCASE unique index works.
func TestQCEmailUniqueIsCaseInsensitive(t *testing.T) {
	st := qcOpen(t)
	ctx := context.Background()
	qcUser(t, st, "Mixed@Example.com")
	if _, err := st.DB.ExecContext(ctx, `INSERT INTO users (email) VALUES ('mixed@example.com')`); err == nil {
		t.Fatal("duplicate email differing only in case should violate the unique index")
	}
	var id int64
	if err := st.DB.QueryRowContext(ctx, `SELECT id FROM users WHERE email = 'MIXED@EXAMPLE.COM'`).Scan(&id); err != nil {
		t.Fatalf("case-insensitive lookup: %v", err)
	}
}

// TestQCForeignKeyCascades verifies every child row leaves with its post.
func TestQCForeignKeyCascades(t *testing.T) {
	st := qcOpen(t)
	ctx := context.Background()
	author := qcUser(t, st, "author@example.com")
	voter := qcUser(t, st, "voter@example.com")
	post := qcPost(t, st, author, "cascade me", "open")

	var catID int64
	if err := st.DB.QueryRowContext(ctx, `SELECT id FROM categories WHERE slug = 'idea'`).Scan(&catID); err != nil {
		t.Fatal(err)
	}
	if _, err := st.DB.ExecContext(ctx, `UPDATE posts SET category_id = ? WHERE id = ?`, catID, post); err != nil {
		t.Fatal(err)
	}
	if _, err := st.DB.ExecContext(ctx, `INSERT INTO votes (post_id, user_id) VALUES (?, ?)`, post, voter); err != nil {
		t.Fatal(err)
	}
	var comment int64
	if err := st.DB.QueryRowContext(ctx, `INSERT INTO comments (post_id, author_id, body) VALUES (?, ?, 'hi') RETURNING id`, post, voter).Scan(&comment); err != nil {
		t.Fatal(err)
	}
	if _, err := st.DB.ExecContext(ctx, `INSERT INTO post_follows (post_id, user_id) VALUES (?, ?)`, post, voter); err != nil {
		t.Fatal(err)
	}
	if _, err := st.DB.ExecContext(ctx, `INSERT INTO notifications (user_id, post_id, comment_id, kind, status) VALUES (?, ?, ?, 'comment', '')`, author, post, comment); err != nil {
		t.Fatal(err)
	}
	if _, err := st.DB.ExecContext(ctx,
		`INSERT INTO attachments (post_id, uploader_id, filename, mime, size_bytes, width, height) VALUES (?, ?, 'one.png', 'image/png', 1, 1, 1)`,
		post, author); err != nil {
		t.Fatal(err)
	}
	if _, err := st.DB.ExecContext(ctx,
		`INSERT INTO attachments (comment_id, uploader_id, filename, mime, size_bytes, width, height) VALUES (?, ?, 'two.png', 'image/png', 1, 1, 1)`,
		comment, author); err != nil {
		t.Fatal(err)
	}

	if _, err := st.DB.ExecContext(ctx, `DELETE FROM posts WHERE id = ?`, post); err != nil {
		t.Fatal(err)
	}
	for table, query := range map[string]string{
		"votes":         `SELECT COUNT(*) FROM votes WHERE post_id = ` + fmt.Sprint(post),
		"comments":      `SELECT COUNT(*) FROM comments WHERE post_id = ` + fmt.Sprint(post),
		"post_follows":  `SELECT COUNT(*) FROM post_follows WHERE post_id = ` + fmt.Sprint(post),
		"notifications": `SELECT COUNT(*) FROM notifications WHERE post_id = ` + fmt.Sprint(post),
		"attachments":   `SELECT COUNT(*) FROM attachments WHERE post_id = ` + fmt.Sprint(post) + ` OR comment_id = ` + fmt.Sprint(comment),
	} {
		var n int
		if err := st.DB.QueryRowContext(ctx, query).Scan(&n); err != nil {
			t.Fatalf("%s: %v", table, err)
		}
		if n != 0 {
			t.Fatalf("%s left %d rows after the post was deleted", table, n)
		}
	}
	var fts int
	if err := st.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM posts_fts`).Scan(&fts); err != nil {
		t.Fatal(err)
	}
	if fts != 0 {
		t.Fatalf("posts_fts left %d rows", fts)
	}

	// Deleting a category detaches posts instead of deleting them.
	if _, err := st.DB.ExecContext(ctx, `INSERT INTO posts (author_id, title, category_id) VALUES (?, 'keeps living', ?)`, author, catID); err != nil {
		t.Fatal(err)
	}
	if _, err := st.DB.ExecContext(ctx, `DELETE FROM categories WHERE id = ?`, catID); err != nil {
		t.Fatal(err)
	}
	var cat sql.NullInt64
	if err := st.DB.QueryRowContext(ctx, `SELECT category_id FROM posts WHERE title = 'keeps living'`).Scan(&cat); err != nil {
		t.Fatal(err)
	}
	if cat.Valid {
		t.Fatalf("category_id = %v after category delete, want NULL", cat)
	}
}

// TestQCPragmas checks the connection settings the store promises.
func TestQCPragmas(t *testing.T) {
	path := filepath.Join(t.TempDir(), "pragmas.db")
	st, err := Open(context.Background(), path)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	for pragma, want := range map[string]string{
		"foreign_keys": "1",
		"busy_timeout": "5000",
		"journal_mode": "wal",
		"synchronous":  "1",
	} {
		var got string
		if err := st.DB.QueryRowContext(context.Background(), `PRAGMA `+pragma).Scan(&got); err != nil {
			t.Fatalf("%s: %v", pragma, err)
		}
		if got != want {
			t.Errorf("PRAGMA %s = %q, want %q", pragma, got, want)
		}
	}
}

// TestQCListPostsSearch validates search results and merged filtering.
func TestQCListPostsSearch(t *testing.T) {
	st := qcOpen(t)
	ctx := context.Background()
	uid := qcUser(t, st, "a@example.com")
	keep := qcPost(t, st, uid, "Export invoices to CSV", "open")
	merged := qcPost(t, st, uid, "Export invoices as spreadsheets", "open")
	other := qcPost(t, st, uid, "Dark mode", "open")
	if _, err := st.DB.ExecContext(ctx, `UPDATE posts SET body = 'night theme' WHERE id = ?`, other); err != nil {
		t.Fatal(err)
	}
	if _, err := st.DB.ExecContext(ctx, `UPDATE posts SET merged_into_id = ? WHERE id = ?`, keep, merged); err != nil {
		t.Fatal(err)
	}

	rows, err := st.ListPosts(ctx, ListParams{Query: "export", Limit: 20})
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 1 || rows[0].ID != keep {
		t.Fatalf("export search = %+v, want only merged-target %d", rows, keep)
	}
	rows, err = st.ListPosts(ctx, ListParams{Query: "night", Limit: 20})
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 1 || rows[0].ID != other {
		t.Fatalf("body search = %+v, want %d", rows, other)
	}
	rows, err = st.SimilarPosts(ctx, "exporting invoices", 5, uid)
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 1 || rows[0].ID != keep {
		t.Fatalf("similar = %+v, want only %d", rows, keep)
	}
}

// TestQCListChangelogOrder checks the pinned index still returns published,
// shipped, unmerged ideas newest first.
func TestQCListChangelogOrder(t *testing.T) {
	st := qcOpen(t)
	ctx := context.Background()
	uid := qcUser(t, st, "a@example.com")
	insert := func(title, status string, published any) int64 {
		t.Helper()
		var id int64
		if err := st.DB.QueryRowContext(ctx,
			`INSERT INTO posts (author_id, title, status, status_key, changelog_published_at) VALUES (?, ?, ?, ?, ?) RETURNING id`,
			uid, title, status, status, published).Scan(&id); err != nil {
			t.Fatal(err)
		}
		return id
	}
	first := insert("first release", "done", int64(100))
	second := insert("second release", "done", int64(200))
	insert("not shipped", "open", int64(300))
	insert("unpublished", "done", nil)
	merged := insert("merged release", "done", int64(400))
	if _, err := st.DB.ExecContext(ctx, `UPDATE posts SET merged_into_id = ? WHERE id = ?`, second, merged); err != nil {
		t.Fatal(err)
	}

	rows, err := st.ListChangelog(ctx, 50)
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 2 || rows[0].ID != second || rows[1].ID != first {
		t.Fatalf("changelog = %+v, want [%d %d]", rows, second, first)
	}
}

// TestQCFTSPrefixAndStemming documents the search tokenizer behavior.
func TestQCFTSPrefixAndStemming(t *testing.T) {
	st := qcOpen(t)
	ctx := context.Background()
	uid := qcUser(t, st, "a@example.com")
	qcPost(t, st, uid, "Exporting invoices", "open")
	for _, q := range []string{"export", "EXPORT", "expor", "invoice", "invoices", "exporting"} {
		rows, err := st.ListPosts(ctx, ListParams{Query: q, Limit: 5})
		if err != nil {
			t.Fatalf("%q: %v", q, err)
		}
		if len(rows) != 1 {
			t.Errorf("query %q: got %d rows, want 1", q, len(rows))
		}
	}
}

// TestQCRollbackKeepsFTSInSync rolls back writes and checks both tables.
func TestQCRollbackKeepsFTSInSync(t *testing.T) {
	st := qcOpen(t)
	ctx := context.Background()
	uid := qcUser(t, st, "a@example.com")
	wantErr := fmt.Errorf("rollback")
	err := st.Tx(ctx, func(q *db.Queries) error {
		id, err := q.CreatePost(ctx, db.CreatePostParams{
			AuthorID: uid, Title: "rolled back idea", Status: "open", StatusKey: qcNullString("open"),
		})
		if err != nil {
			return err
		}
		if err := q.UpdatePost(ctx, db.UpdatePostParams{Title: "renamed before rollback", ID: id}); err != nil {
			return err
		}
		return wantErr
	})
	if err != wantErr {
		t.Fatalf("Tx error = %v", err)
	}
	var posts, fts int
	if err := st.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM posts`).Scan(&posts); err != nil {
		t.Fatal(err)
	}
	if err := st.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM posts_fts`).Scan(&fts); err != nil {
		t.Fatal(err)
	}
	if posts != 0 || fts != 0 {
		t.Fatalf("after rollback posts=%d fts=%d, want 0/0", posts, fts)
	}
}

// TestQCBigExcludeCursorWithSearch keeps the cursor and FTS path under the
// SQLite bound-parameter limit together.
func TestQCBigExcludeCursorWithSearch(t *testing.T) {
	st := qcOpen(t)
	ctx := context.Background()
	uid := qcUser(t, st, "a@example.com")
	qcPost(t, st, uid, "searchable idea", "open")
	ids := make([]int64, 30000)
	for i := range ids {
		ids[i] = int64(i + 1)
	}
	if _, err := st.ListPosts(ctx, ListParams{Sort: "top", Limit: 21, Query: "searchable", ExcludeIDs: ids}); err != nil {
		t.Fatalf("30000-id cursor with search: %v", err)
	}
}

// TestQCTwoStoresWrite ensures WAL + busy_timeout let two connections share a
// database file without spurious SQLITE_BUSY.
func TestQCTwoStoresWrite(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "two.db")
	s1, err := Open(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	defer s1.Close()
	s2, err := Open(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	defer s2.Close()
	uid := qcUser(t, s1, "two@example.com")
	stores := []*Store{s1, s2}
	const n = 12
	var wg sync.WaitGroup
	errs := make(chan error, n)
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			st := stores[i%2]
			err := st.Tx(ctx, func(q *db.Queries) error {
				_, err := q.CreatePost(ctx, db.CreatePostParams{
					AuthorID: uid, Title: fmt.Sprintf("shared %d", i), Status: "open", StatusKey: qcNullString("open"),
				})
				return err
			})
			if err != nil {
				errs <- err
			}
		}(i)
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		t.Errorf("cross-connection write: %v", err)
	}
}

// TestQCListVotedPostsHonorsUnvoteAfterMerge covers the merge + unvote path:
// the source vote row survives the merge, so walking it makes the user look
// like they still vote for the target after they removed that vote.
func TestQCListVotedPostsHonorsUnvoteAfterMerge(t *testing.T) {
	st := qcOpen(t)
	ctx := context.Background()
	author := qcUser(t, st, "author@example.com")
	voter := qcUser(t, st, "voter@example.com")
	target := qcPost(t, st, author, "target idea", "open")
	source := qcPost(t, st, author, "duplicate idea", "open")
	if _, err := st.DB.ExecContext(ctx, `INSERT INTO votes (post_id, user_id) VALUES (?, ?)`, source, voter); err != nil {
		t.Fatal(err)
	}
	// Emulate MergePost: copy votes to the target, then hide the source.
	if _, err := st.DB.ExecContext(ctx,
		`INSERT OR IGNORE INTO votes (post_id, user_id, created_at) SELECT ?, user_id, created_at FROM votes WHERE post_id = ?`,
		target, source); err != nil {
		t.Fatal(err)
	}
	if _, err := st.DB.ExecContext(ctx, `UPDATE posts SET merged_into_id = ? WHERE id = ?`, target, source); err != nil {
		t.Fatal(err)
	}
	rows, err := st.ListVotedPosts(ctx, voter, 50)
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 1 || rows[0].ID != target {
		t.Fatalf("after merge voted activity = %+v, want target %d", rows, target)
	}
	// The voter removes their vote on the visible target.
	if _, err := st.DB.ExecContext(ctx, `DELETE FROM votes WHERE post_id = ? AND user_id = ?`, target, voter); err != nil {
		t.Fatal(err)
	}
	var voted bool
	if err := st.DB.QueryRowContext(ctx,
		`SELECT EXISTS (SELECT 1 FROM votes WHERE post_id = ? AND user_id = ?)`, target, voter).Scan(&voted); err != nil {
		t.Fatal(err)
	}
	if voted {
		t.Fatal("target vote row should be gone")
	}
	rows, err = st.ListVotedPosts(ctx, voter, 50)
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 0 {
		t.Fatalf("after unvote voted activity = %+v, want empty", rows)
	}
}
