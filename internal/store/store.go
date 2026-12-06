// Package store owns the SQLite database: opening, migrations, transactions,
// sqlc-generated queries (package db) and a few hand-written dynamic queries.
package store

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"embed"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"slices"
	"strings"
	"time"

	_ "modernc.org/sqlite" // pure-Go driver, registers "sqlite"

	"wada-feedback/internal/store/db"
)

//go:embed migrations/*.sql
var migrations embed.FS

type Store struct {
	DB *sql.DB
	*db.Queries
}

// Open opens (or creates) the SQLite database and applies pending migrations.
// Use path ":memory:" for tests.
func Open(ctx context.Context, path string) (*Store, error) {
	pragmas := "_pragma=foreign_keys(1)&_pragma=busy_timeout(5000)&_txlock=immediate"
	var dsn string
	if path == ":memory:" {
		dsn = "file::memory:?" + pragmas
	} else {
		dsn = "file:" + path + "?" + pragmas + "&_pragma=synchronous(NORMAL)"
	}
	sqlDB, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, err
	}
	// Single connection prevents SQLITE_BUSY on concurrent writes (and keeps :memory: intact).
	sqlDB.SetMaxOpenConns(1)
	if err := sqlDB.PingContext(ctx); err != nil {
		sqlDB.Close()
		return nil, fmt.Errorf("ping sqlite: %w", err)
	}
	if path != ":memory:" {
		if err := ensureWAL(ctx, sqlDB); err != nil {
			sqlDB.Close()
			return nil, err
		}
	}
	if err := migrate(ctx, sqlDB); err != nil {
		sqlDB.Close()
		return nil, err
	}
	if err := ensureFTS(ctx, sqlDB); err != nil {
		sqlDB.Close()
		return nil, err
	}
	if err := flattenMergeChains(ctx, sqlDB); err != nil {
		sqlDB.Close()
		return nil, err
	}
	return &Store{DB: sqlDB, Queries: db.New(sqlDB)}, nil
}

// ensureWAL switches the file to WAL once. Doing it on every connection via the
// DSN makes Ping fail with SQLITE_BUSY while another process writes; the mode
// is persistent, so only a database that is not WAL yet needs the write.
func ensureWAL(ctx context.Context, sqlDB *sql.DB) error {
	const attempts = 100
	for attempt := 0; ; attempt++ {
		var mode string
		err := sqlDB.QueryRowContext(ctx, `PRAGMA journal_mode`).Scan(&mode)
		if err == nil && strings.EqualFold(mode, "wal") {
			return nil
		}
		if err == nil {
			err = sqlDB.QueryRowContext(ctx, `PRAGMA journal_mode=WAL`).Scan(&mode)
			if err == nil {
				if strings.EqualFold(mode, "wal") {
					return nil
				}
				return fmt.Errorf("journal_mode is %q, want wal", mode)
			}
		}
		// journal_mode changes take locks that busy_timeout does not cover.
		if !strings.Contains(err.Error(), "SQLITE_BUSY") && !strings.Contains(err.Error(), "database is locked") {
			return fmt.Errorf("journal_mode: %w", err)
		}
		if attempt == attempts {
			return fmt.Errorf("journal_mode: %w", err)
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(50 * time.Millisecond):
		}
	}
}

// ensureFTS repairs an external-content index that drifted (manual edits,
// restores, crashes). The check is cheap and read-only on a healthy database.
func ensureFTS(ctx context.Context, sqlDB *sql.DB) error {
	if _, err := sqlDB.ExecContext(ctx, `INSERT INTO posts_fts(posts_fts) VALUES('integrity-check')`); err == nil {
		return nil
	}
	if _, err := sqlDB.ExecContext(ctx, `INSERT INTO posts_fts(posts_fts) VALUES('rebuild')`); err != nil {
		return fmt.Errorf("rebuild posts_fts: %w", err)
	}
	return nil
}

func migrate(ctx context.Context, sqlDB *sql.DB) error {
	if _, err := sqlDB.ExecContext(ctx, `CREATE TABLE IF NOT EXISTS schema_migrations (
		version    TEXT    PRIMARY KEY,
		applied_at INTEGER NOT NULL DEFAULT (unixepoch()),
		checksum   TEXT    NOT NULL DEFAULT ''
	)`); err != nil {
		return fmt.Errorf("create schema_migrations: %w", err)
	}
	// Databases created before checksums existed need the column, then a
	// one-time backfill so later edits to an applied file are caught.
	var hasChecksum int
	if err := sqlDB.QueryRowContext(ctx,
		`SELECT COUNT(*) FROM pragma_table_info('schema_migrations') WHERE name = 'checksum'`).Scan(&hasChecksum); err != nil {
		return fmt.Errorf("inspect schema_migrations: %w", err)
	}
	if hasChecksum == 0 {
		if _, err := sqlDB.ExecContext(ctx,
			`ALTER TABLE schema_migrations ADD COLUMN checksum TEXT NOT NULL DEFAULT ''`); err != nil {
			return fmt.Errorf("add migration checksum: %w", err)
		}
	}
	entries, err := fs.ReadDir(migrations, "migrations")
	if err != nil {
		return err
	}
	var files []string
	for _, e := range entries {
		if !e.IsDir() && strings.HasSuffix(e.Name(), ".sql") {
			files = append(files, e.Name())
		}
	}
	slices.Sort(files)
	for _, name := range files {
		raw, err := fs.ReadFile(migrations, "migrations/"+name)
		if err != nil {
			return err
		}
		sum := sha256.Sum256(raw)
		checksum := hex.EncodeToString(sum[:])

		var applied string
		err = sqlDB.QueryRowContext(ctx, `SELECT checksum FROM schema_migrations WHERE version = ?`, name).Scan(&applied)
		if err == nil {
			if applied == "" {
				if _, err := sqlDB.ExecContext(ctx,
					`UPDATE schema_migrations SET checksum = ? WHERE version = ?`, checksum, name); err != nil {
					return fmt.Errorf("record migration checksum %s: %w", name, err)
				}
			} else if applied != checksum {
				return fmt.Errorf("migration %s changed after it was applied; add a new migration instead", name)
			}
			continue
		}
		if !errors.Is(err, sql.ErrNoRows) {
			return err
		}

		tx, err := sqlDB.BeginTx(ctx, nil)
		if err != nil {
			return err
		}
		// Another process may have applied this migration while we waited for
		// the write lock; re-check inside the transaction before running it.
		var exists int
		if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM schema_migrations WHERE version = ?`, name).Scan(&exists); err != nil {
			_ = tx.Rollback()
			return err
		}
		if exists > 0 {
			_ = tx.Rollback()
			continue
		}
		if _, err := tx.ExecContext(ctx, string(raw)); err != nil {
			_ = tx.Rollback()
			return fmt.Errorf("migrate %s: %w", name, err)
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO schema_migrations (version, checksum) VALUES (?, ?)`, name, checksum); err != nil {
			_ = tx.Rollback()
			return fmt.Errorf("record migration %s: %w", name, err)
		}
		if err := tx.Commit(); err != nil {
			return fmt.Errorf("commit migration %s: %w", name, err)
		}
		slog.Info("applied migration", "version", name)
	}
	return nil
}

func (s *Store) Close() error { return s.DB.Close() }

// flattenMergeChains repairs databases created before merge links were kept
// one level deep. New merges flatten their sources in the same transaction;
// this is only for files that already contain A -> B -> C links.
func flattenMergeChains(ctx context.Context, sqlDB *sql.DB) error {
	// Most opens have nothing to repair; skip the write lock when so.
	var anyMerged bool
	if err := sqlDB.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM posts WHERE merged_into_id IS NOT NULL)`).Scan(&anyMerged); err != nil {
		return fmt.Errorf("flatten merge chains: %w", err)
	}
	if !anyMerged {
		return nil
	}
	for range 128 {
		res, err := sqlDB.ExecContext(ctx, `
			UPDATE posts AS p
			SET merged_into_id = (
				SELECT next.merged_into_id FROM posts AS next WHERE next.id = p.merged_into_id
			)
			WHERE p.merged_into_id IS NOT NULL
			  AND (
				SELECT next.merged_into_id FROM posts AS next WHERE next.id = p.merged_into_id
			  ) IS NOT NULL`)
		if err != nil {
			return fmt.Errorf("flatten merge chains: %w", err)
		}
		n, err := res.RowsAffected()
		if err != nil {
			return fmt.Errorf("flatten merge chains: %w", err)
		}
		if n == 0 {
			return nil
		}
	}
	return fmt.Errorf("flatten merge chains: links did not stabilise (possible cycle)")
}

// Tx runs fn inside a transaction. It commits if fn returns nil, otherwise rolls back.
func (s *Store) Tx(ctx context.Context, fn func(q *db.Queries) error) error {
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback() //nolint:errcheck // no-op after commit
	if err := fn(s.Queries.WithTx(tx)); err != nil {
		return err
	}
	return tx.Commit()
}

// ---- hand-written dynamic queries (filters + FTS5 are awkward in sqlc) ----

// PostSummary is a post as shown in lists.
type PostSummary struct {
	ID           int64
	Title        string
	StatusKey    string
	StatusName   string
	StatusKind   string
	VoteCount    int64
	CommentCount int64
	CreatedAt    int64
	UpdatedAt    int64
	AuthorName   string
	Voted        bool
	CategoryID   sql.NullInt64
	CategorySlug string
	CategoryName string
}

type ListParams struct {
	Sort           string   // "top" (default), "new", "trending", or "updated" (last status/response change first)
	StatusKeys     []string // named statuses; empty = any
	StatusKinds    []string // behavior stages (planned, done…); empty = any
	CategorySlug   string   // empty = any
	Query          string   // full-text search; empty = none
	AfterVotes     int64    // keyset cursor for sort=top: below this vote count...
	AfterCreatedAt int64    // ...and for sort=new: below this creation time...
	AfterID        int64    // ...and this id
	ExcludeIDs     []int64  // sort=top cursor: posts already shown, never return them again
	Limit          int
	ViewerID       int64 // 0 = anonymous
	Mine           bool  // only posts the viewer wrote or voted for (needs ViewerID)
	TrendingSince  int64 // sort=trending: count votes cast at or after this unix time
}

func (s *Store) ListPosts(ctx context.Context, p ListParams) ([]PostSummary, error) {
	var (
		b    strings.Builder
		args []any
	)
	b.WriteString(`SELECT p.id, p.title, COALESCE(p.status_key, p.status), COALESCE(st.name, ''), p.status,
		p.vote_count, p.comment_count, p.created_at,
		COALESCE(a.name, ''),
		EXISTS (SELECT 1 FROM votes v WHERE v.post_id = p.id AND v.user_id = ?),
		p.category_id, COALESCE(c.slug, ''), COALESCE(c.name, ''), p.updated_at
		FROM posts p`)
	args = append(args, p.ViewerID)

	match := FTSQuery(p.Query, false)
	if match != "" {
		b.WriteString(` JOIN posts_fts f ON f.rowid = p.id AND posts_fts MATCH ?`)
		args = append(args, match)
	} else if strings.TrimSpace(p.Query) != "" {
		return []PostSummary{}, nil // query had no searchable words
	}
	// Without a hint SQLite drives these unfiltered sorts from the
	// merged_into_id index and builds a temp B-tree over every post. The
	// matching order index already exists, so pin it for those cases.
	if match == "" && len(p.StatusKeys) == 0 && len(p.StatusKinds) == 0 && p.CategorySlug == "" && !p.Mine && p.Sort != "trending" {
		switch p.Sort {
		case "updated":
			b.WriteString(` INDEXED BY posts_updated`)
		case "new":
			b.WriteString(` INDEXED BY posts_created`)
		default:
			b.WriteString(` INDEXED BY posts_votes`)
		}
	}
	b.WriteString(` JOIN users a ON a.id = p.author_id
		LEFT JOIN categories c ON c.id = p.category_id
		LEFT JOIN statuses st ON st.slug = p.status_key
		WHERE p.merged_into_id IS NULL`)
	if len(p.StatusKeys) > 0 {
		b.WriteString(` AND p.status_key IN (?` + strings.Repeat(`, ?`, len(p.StatusKeys)-1) + `)`)
		for _, st := range p.StatusKeys {
			args = append(args, st)
		}
	}
	if len(p.StatusKinds) > 0 {
		b.WriteString(` AND p.status IN (?` + strings.Repeat(`, ?`, len(p.StatusKinds)-1) + `)`)
		for _, st := range p.StatusKinds {
			args = append(args, st)
		}
	}
	if p.CategorySlug != "" {
		b.WriteString(` AND c.slug = ?`)
		args = append(args, p.CategorySlug)
	}
	if p.Mine {
		b.WriteString(` AND (p.author_id = ? OR EXISTS (SELECT 1 FROM votes mv WHERE mv.post_id = p.id AND mv.user_id = ?))`)
		args = append(args, p.ViewerID, p.ViewerID)
	}
	if p.Sort == "trending" {
		// Momentum: votes cast recently, then all-time votes. Paged with the
		// same seen-id cursor as top, since the score moves between requests.
		if len(p.ExcludeIDs) > 0 {
			b.WriteString(` AND p.id NOT IN (?` + strings.Repeat(`, ?`, len(p.ExcludeIDs)-1) + `)`)
			for _, id := range p.ExcludeIDs {
				args = append(args, id)
			}
		}
		b.WriteString(` ORDER BY (SELECT COUNT(*) FROM votes tv WHERE tv.post_id = p.id AND tv.created_at >= ?) DESC,
			p.vote_count DESC, p.id DESC LIMIT ?`)
		args = append(args, p.TrendingSince, p.Limit)
		return s.queryPosts(ctx, s.DB, b.String(), args...)
	}
	if p.Sort == "updated" {
		// Roadmap changelog: order by the last change to the post, which is when
		// an idea was shipped or received its official response.
		b.WriteString(` ORDER BY p.updated_at DESC, p.id DESC LIMIT ?`)
		args = append(args, p.Limit)
	} else if p.Sort == "new" {
		if p.AfterID > 0 {
			b.WriteString(` AND (p.created_at < ? OR (p.created_at = ? AND p.id < ?))`)
			args = append(args, p.AfterCreatedAt, p.AfterCreatedAt, p.AfterID)
		}
		b.WriteString(` ORDER BY p.created_at DESC, p.id DESC LIMIT ?`)
		args = append(args, p.Limit)
	} else {
		if len(p.ExcludeIDs) > 0 {
			b.WriteString(` AND p.id NOT IN (?` + strings.Repeat(`, ?`, len(p.ExcludeIDs)-1) + `)`)
			for _, id := range p.ExcludeIDs {
				args = append(args, id)
			}
		} else if p.AfterID > 0 {
			// Legacy cursor issued before the seen-id format.
			b.WriteString(` AND (p.vote_count < ? OR (p.vote_count = ? AND p.id < ?))`)
			args = append(args, p.AfterVotes, p.AfterVotes, p.AfterID)
		}
		b.WriteString(` ORDER BY p.vote_count DESC, p.id DESC LIMIT ?`)
		args = append(args, p.Limit)
	}
	return s.queryPosts(ctx, s.DB, b.String(), args...)
}

// ExportIdea is one row of the ideas CSV export.
type ExportIdea struct {
	ID, Votes, CreatedAt                                    int64
	Title, Body, Status, Category, AuthorEmail, AuthorName string
	Response                                                string
}

// ExportIdeas returns every visible idea (merged duplicates excluded), oldest first.
func (s *Store) ExportIdeas(ctx context.Context) ([]ExportIdea, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT p.id, p.title, p.body,
		COALESCE(NULLIF(st.name, ''), p.status), COALESCE(c.name, ''), p.vote_count,
		COALESCE(a.email, ''), COALESCE(a.name, ''), p.response, p.created_at
		FROM posts p
		LEFT JOIN users a ON a.id = p.author_id
		LEFT JOIN categories c ON c.id = p.category_id
		LEFT JOIN statuses st ON st.slug = p.status_key
		WHERE p.merged_into_id IS NULL
		ORDER BY p.created_at, p.id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []ExportIdea
	for rows.Next() {
		var e ExportIdea
		if err := rows.Scan(&e.ID, &e.Title, &e.Body, &e.Status, &e.Category, &e.Votes,
			&e.AuthorEmail, &e.AuthorName, &e.Response, &e.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

// ExportComment is one row of the comments CSV export.
type ExportComment struct {
	PostTitle, Body, AuthorEmail, AuthorName string
	CreatedAt                                int64
}

// ExportComments returns comments on visible ideas, oldest first.
func (s *Store) ExportComments(ctx context.Context) ([]ExportComment, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT p.title, cm.body, COALESCE(a.email, ''), COALESCE(a.name, ''), cm.created_at
		FROM comments cm
		JOIN posts p ON p.id = cm.post_id AND p.merged_into_id IS NULL
		LEFT JOIN users a ON a.id = cm.author_id
		ORDER BY cm.created_at, cm.id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []ExportComment
	for rows.Next() {
		var e ExportComment
		if err := rows.Scan(&e.PostTitle, &e.Body, &e.AuthorEmail, &e.AuthorName, &e.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

// SitemapPost is one public idea URL for sitemap.xml.
type SitemapPost struct {
	ID        int64
	Title     string
	UpdatedAt int64
}

// SitemapPosts lists visible ideas, most recently changed first.
func (s *Store) SitemapPosts(ctx context.Context, limit int) ([]SitemapPost, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT id, title, updated_at FROM posts
		WHERE merged_into_id IS NULL ORDER BY updated_at DESC, id DESC LIMIT ?`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []SitemapPost
	for rows.Next() {
		var p SitemapPost
		if err := rows.Scan(&p.ID, &p.Title, &p.UpdatedAt); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

// PostResponses returns the official response of each post that has one, by id.
func (s *Store) PostResponses(ctx context.Context, ids []int64) (map[int64]string, error) {
	out := map[int64]string{}
	if len(ids) == 0 {
		return out, nil
	}
	args := make([]any, len(ids))
	for i, id := range ids {
		args[i] = id
	}
	rows, err := s.DB.QueryContext(ctx, `SELECT id, response FROM posts WHERE response != '' AND id IN (?`+
		strings.Repeat(`, ?`, len(ids)-1)+`)`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var (
			id   int64
			resp string
		)
		if err := rows.Scan(&id, &resp); err != nil {
			return nil, err
		}
		out[id] = resp
	}
	return out, rows.Err()
}

// CountPostsByStatusKind counts visible posts in a behavior stage.
func (s *Store) CountPostsByStatusKind(ctx context.Context, kind string) (int64, error) {
	var n int64
	err := s.DB.QueryRowContext(ctx,
		`SELECT COUNT(*) FROM posts WHERE merged_into_id IS NULL AND status = ?`, kind).Scan(&n)
	return n, err
}

// SimilarPosts returns up to limit posts whose title/body best match text (any word).
func (s *Store) SimilarPosts(ctx context.Context, text string, limit int, viewerID int64) ([]PostSummary, error) {
	match := FTSQuery(text, true)
	if match == "" {
		return []PostSummary{}, nil
	}
	return s.queryPosts(ctx, s.DB, `SELECT p.id, p.title, COALESCE(p.status_key, p.status), COALESCE(st.name, ''), p.status,
		p.vote_count, p.comment_count, p.created_at,
		COALESCE(a.name, ''),
		EXISTS (SELECT 1 FROM votes v WHERE v.post_id = p.id AND v.user_id = ?),
		p.category_id, COALESCE(c.slug, ''), COALESCE(c.name, ''), p.updated_at
		FROM posts_fts f
		JOIN posts p ON p.id = f.rowid
		JOIN users a ON a.id = p.author_id
		LEFT JOIN categories c ON c.id = p.category_id
		LEFT JOIN statuses st ON st.slug = p.status_key
		WHERE posts_fts MATCH ? AND p.merged_into_id IS NULL
		ORDER BY bm25(posts_fts, 3.0, 1.0), p.vote_count DESC
		LIMIT ?`, viewerID, match, limit)
}

// ListSubmittedPosts returns up to limit posts authored by userID, newest first.
func (s *Store) ListSubmittedPosts(ctx context.Context, userID int64, limit int) ([]PostSummary, error) {
	return s.queryPosts(ctx, s.DB, `SELECT p.id, p.title, COALESCE(p.status_key, p.status), COALESCE(st.name, ''), p.status,
		p.vote_count, p.comment_count, p.created_at,
		COALESCE(a.name, ''),
		EXISTS (SELECT 1 FROM votes v WHERE v.post_id = p.id AND v.user_id = ?),
		p.category_id, COALESCE(c.slug, ''), COALESCE(c.name, ''), p.updated_at
		FROM posts p
		JOIN users a ON a.id = p.author_id
		LEFT JOIN categories c ON c.id = p.category_id
		LEFT JOIN statuses st ON st.slug = p.status_key
		WHERE p.author_id = ? AND p.merged_into_id IS NULL
		ORDER BY p.id DESC
		LIMIT ?`, userID, userID, limit)
}

// ListVotedPosts returns up to limit posts voted on by userID, most recently voted first.
// Merges copy votes to the surviving post, so reading the vote rows directly keeps
// activity in step with the visible board: stale rows on hidden duplicates (left
// behind when a voter later removes their vote from the target) are ignored.
func (s *Store) ListVotedPosts(ctx context.Context, userID int64, limit int) ([]PostSummary, error) {
	return s.queryPosts(ctx, s.DB, `SELECT p.id, p.title, COALESCE(p.status_key, p.status), COALESCE(st.name, ''), p.status,
		p.vote_count, p.comment_count, p.created_at,
		COALESCE(a.name, ''),
		1,
		p.category_id, COALESCE(c.slug, ''), COALESCE(c.name, ''), p.updated_at
		FROM votes v
		JOIN posts p ON p.id = v.post_id
		JOIN users a ON a.id = p.author_id
		LEFT JOIN categories c ON c.id = p.category_id
		LEFT JOIN statuses st ON st.slug = p.status_key
		WHERE v.user_id = ? AND p.merged_into_id IS NULL
		ORDER BY v.created_at DESC, p.id DESC
		LIMIT ?`, userID, limit)
}

type queryer interface {
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}

func (s *Store) queryPosts(ctx context.Context, q queryer, query string, args ...any) ([]PostSummary, error) {
	rows, err := q.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []PostSummary{}
	for rows.Next() {
		var p PostSummary
		if err := rows.Scan(&p.ID, &p.Title, &p.StatusKey, &p.StatusName, &p.StatusKind,
			&p.VoteCount, &p.CommentCount, &p.CreatedAt, &p.AuthorName, &p.Voted,
			&p.CategoryID, &p.CategorySlug, &p.CategoryName, &p.UpdatedAt); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

// Activity counts what happened in [from, to): new ideas, votes, comments and members.
type ActivityCounts struct {
	Ideas, Votes, Comments, Members int64
}

func (s *Store) ActivityBetween(ctx context.Context, from, to int64) (ActivityCounts, error) {
	var c ActivityCounts
	err := s.DB.QueryRowContext(ctx, `SELECT
		(SELECT COUNT(*) FROM posts WHERE merged_into_id IS NULL AND created_at >= ?1 AND created_at < ?2),
		(SELECT COUNT(*) FROM votes WHERE created_at >= ?1 AND created_at < ?2),
		(SELECT COUNT(*) FROM comments WHERE created_at >= ?1 AND created_at < ?2),
		(SELECT COUNT(*) FROM users WHERE created_at >= ?1 AND created_at < ?2)`, from, to).
		Scan(&c.Ideas, &c.Votes, &c.Comments, &c.Members)
	return c, err
}

// WeeklyActivity buckets votes and new ideas into weeks of 7 days ending at `to`.
// Index 0 is the oldest week. Weeks with no activity are zero, not missing.
func (s *Store) WeeklyActivity(ctx context.Context, to int64, weeks int) (votes, ideas []int64, err error) {
	const week = 7 * 86400
	from := to - int64(weeks)*week
	votes, ideas = make([]int64, weeks), make([]int64, weeks)
	fill := func(query string, into []int64) error {
		rows, err := s.DB.QueryContext(ctx, query, from, from, to)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var i, n int64
			if err := rows.Scan(&i, &n); err != nil {
				return err
			}
			if i >= 0 && i < int64(weeks) {
				into[i] = n
			}
		}
		return rows.Err()
	}
	if err = fill(`SELECT (created_at - ?) / 604800, COUNT(*) FROM votes WHERE created_at >= ? AND created_at < ? GROUP BY 1`, votes); err != nil {
		return nil, nil, err
	}
	if err = fill(`SELECT (created_at - ?) / 604800, COUNT(*) FROM posts WHERE merged_into_id IS NULL AND created_at >= ? AND created_at < ? GROUP BY 1`, ideas); err != nil {
		return nil, nil, err
	}
	return votes, ideas, nil
}

// WaitingIdeas are open ideas with no official response, oldest first:
// the people who have waited longest without hearing back.
func (s *Store) WaitingIdeas(ctx context.Context, viewerID int64, limit int) ([]PostSummary, error) {
	return s.queryPosts(ctx, s.DB, `SELECT p.id, p.title, COALESCE(p.status_key, p.status), COALESCE(st.name, ''), p.status,
		p.vote_count, p.comment_count, p.created_at,
		COALESCE(a.name, ''),
		EXISTS (SELECT 1 FROM votes v WHERE v.post_id = p.id AND v.user_id = ?),
		p.category_id, COALESCE(c.slug, ''), COALESCE(c.name, ''), p.updated_at
		FROM posts p
		JOIN users a ON a.id = p.author_id
		LEFT JOIN categories c ON c.id = p.category_id
		LEFT JOIN statuses st ON st.slug = p.status_key
		WHERE p.merged_into_id IS NULL AND p.status = 'open' AND p.response = ''
		ORDER BY p.created_at, p.id LIMIT ?`, viewerID, limit)
}
