// Package store owns the SQLite database: opening, migrations, transactions, and typed queries.
package store

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"database/sql/driver"
	"embed"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"slices"
	"strings"
	"sync/atomic"
	"time"

	"modernc.org/sqlite"
)

//go:embed migrations/*.sql
var migrations embed.FS

type Store struct {
	DB *sql.DB
	*Queries
	gen *atomic.Uint64
}

type hookConnector struct {
	driver.Connector
	gen *atomic.Uint64
}

func (c hookConnector) Connect(ctx context.Context) (driver.Conn, error) {
	conn, err := c.Connector.Connect(ctx)
	if err != nil {
		return nil, err
	}
	if hr, ok := conn.(sqlite.HookRegisterer); ok {
		hr.RegisterCommitHook(func() int32 { c.gen.Add(1); return 0 })
	}
	return conn, nil
}

func (s *Store) WriteGen() uint64 { return s.gen.Load() }

func Open(ctx context.Context, path string) (*Store, error) {
	pragmas := "_pragma=foreign_keys(1)&_pragma=busy_timeout(5000)&_pragma=cache_size(-16000)&_pragma=temp_store(MEMORY)&_txlock=immediate"
	dsn := "file::memory:?" + pragmas
	if path != ":memory:" {
		dsn = "file:" + path + "?" + pragmas + "&_pragma=synchronous(NORMAL)"
	}
	base, err := sqlite.NewConnector(dsn)
	if err != nil {
		return nil, err
	}
	gen := &atomic.Uint64{}
	sqlDB := sql.OpenDB(hookConnector{Connector: base, gen: gen})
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
	return &Store{DB: sqlDB, Queries: &Queries{q: sqlDB}, gen: gen}, nil
}

func ensureWAL(ctx context.Context, sqlDB *sql.DB) error {
	for attempt := 0; ; attempt++ {
		var mode string
		err := sqlDB.QueryRowContext(ctx, `PRAGMA journal_mode`).Scan(&mode)
		if err == nil && strings.EqualFold(mode, "wal") {
			return nil
		}
		if err == nil {
			if err = sqlDB.QueryRowContext(ctx, `PRAGMA journal_mode=WAL`).Scan(&mode); err == nil {
				if strings.EqualFold(mode, "wal") {
					return nil
				}
				return fmt.Errorf("journal_mode is %q, want wal", mode)
			}
		}
		if !strings.Contains(err.Error(), "SQLITE_BUSY") && !strings.Contains(err.Error(), "database is locked") {
			return fmt.Errorf("journal_mode: %w", err)
		}
		if attempt == 100 {
			return fmt.Errorf("journal_mode: %w", err)
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(50 * time.Millisecond):
		}
	}
}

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
		version TEXT PRIMARY KEY, applied_at INTEGER NOT NULL DEFAULT (unixepoch()), checksum TEXT NOT NULL DEFAULT ''
	)`); err != nil {
		return fmt.Errorf("create schema_migrations: %w", err)
	}
	var hasChecksum int
	if err := sqlDB.QueryRowContext(ctx, `SELECT COUNT(*) FROM pragma_table_info('schema_migrations') WHERE name = 'checksum'`).Scan(&hasChecksum); err != nil {
		return fmt.Errorf("inspect schema_migrations: %w", err)
	}
	if hasChecksum == 0 {
		if _, err := sqlDB.ExecContext(ctx, `ALTER TABLE schema_migrations ADD COLUMN checksum TEXT NOT NULL DEFAULT ''`); err != nil {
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
				if _, err := sqlDB.ExecContext(ctx, `UPDATE schema_migrations SET checksum = ? WHERE version = ?`, checksum, name); err != nil {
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

func flattenMergeChains(ctx context.Context, sqlDB *sql.DB) error {
	var anyMerged bool
	if err := sqlDB.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM posts WHERE merged_into_id IS NOT NULL)`).Scan(&anyMerged); err != nil {
		return fmt.Errorf("flatten merge chains: %w", err)
	}
	if !anyMerged {
		return nil
	}
	for range 128 {
		res, err := sqlDB.ExecContext(ctx, `UPDATE posts AS p SET merged_into_id = (SELECT next.merged_into_id FROM posts AS next WHERE next.id = p.merged_into_id)
			WHERE p.merged_into_id IS NOT NULL AND (SELECT next.merged_into_id FROM posts AS next WHERE next.id = p.merged_into_id) IS NOT NULL`)
		if err != nil {
			return fmt.Errorf("flatten merge chains: %w", err)
		}
		if n, err := res.RowsAffected(); err != nil {
			return fmt.Errorf("flatten merge chains: %w", err)
		} else if n == 0 {
			return nil
		}
	}
	return fmt.Errorf("flatten merge chains: links did not stabilise (possible cycle)")
}

func (s *Store) Tx(ctx context.Context, fn func(q *Queries) error) error {
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback() //nolint:errcheck
	if err := fn(&Queries{q: tx}); err != nil {
		return err
	}
	return tx.Commit()
}

// ---- dynamic queries ----

type PostSummary struct {
	ID, VoteCount, CommentCount, CreatedAt, UpdatedAt          int64
	Title, StatusKey, StatusName, StatusKind, AuthorName       string
	Voted, IsFollowing                                         bool
	CategoryID                                                 sql.NullInt64
	CategorySlug, CategoryName, Response                       string
}

type ListParams struct {
	Sort, CategorySlug, Query               string
	StatusKeys, StatusKinds                 []string
	AfterVotes, AfterCreatedAt, AfterID     int64
	ExcludeIDs                              []int64
	Limit                                   int
	ViewerID, TrendingSince                 int64
	Mine, IncludeResponse                   bool
}

const postJoins = ` JOIN users a ON a.id = p.author_id LEFT JOIN categories c ON c.id = p.category_id LEFT JOIN statuses st ON st.slug = p.status_key`

func appendPostSelect(b *strings.Builder, args *[]any, viewerID int64, includeResponse bool) {
	b.WriteString(`SELECT p.id, p.title, COALESCE(p.status_key, p.status), COALESCE(st.name, ''), p.status,
		p.vote_count, p.comment_count, p.created_at, COALESCE(a.name, ''), `)
	if viewerID > 0 {
		b.WriteString(`EXISTS (SELECT 1 FROM votes v WHERE v.post_id = p.id AND v.user_id = ?)`)
		*args = append(*args, viewerID)
	} else {
		b.WriteString(`0`)
	}
	b.WriteString(`, `)
	if viewerID > 0 {
		b.WriteString(`EXISTS (SELECT 1 FROM post_follows f WHERE f.post_id = p.id AND f.user_id = ?)`)
		*args = append(*args, viewerID)
	} else {
		b.WriteString(`0`)
	}
	b.WriteString(`, p.category_id, COALESCE(c.slug, ''), COALESCE(c.name, ''), p.updated_at, `)
	if includeResponse {
		b.WriteString(`p.response`)
	} else {
		b.WriteString(`''`)
	}
}

func (s *Store) ListPosts(ctx context.Context, p ListParams) ([]PostSummary, error) {
	match := FTSQuery(p.Query, false)
	if match == "" && strings.TrimSpace(p.Query) != "" {
		return []PostSummary{}, nil
	}
	unfiltered := match == "" && len(p.StatusKeys) == 0 && len(p.StatusKinds) == 0 && p.CategorySlug == "" && !p.Mine
	if p.Sort == "trending" && unfiltered {
		return s.listTrendingUnfiltered(ctx, p)
	}
	var b strings.Builder
	var args []any
	appendPostSelect(&b, &args, p.ViewerID, p.IncludeResponse)
	b.WriteString(` FROM posts p`)
	if match != "" {
		b.WriteString(` JOIN posts_fts f ON f.rowid = p.id AND posts_fts MATCH ?`)
		args = append(args, match)
	}
	if p.Sort == "trending" {
		b.WriteString(` LEFT JOIN (SELECT post_id, COUNT(*) AS rc FROM votes WHERE created_at >= ? GROUP BY post_id) tv ON tv.post_id = p.id`)
		args = append(args, p.TrendingSince)
	} else if unfiltered {
		idx := map[string]string{"updated": "posts_updated", "new": "posts_created"}[p.Sort]
		if idx == "" {
			idx = "posts_votes"
		}
		b.WriteString(` INDEXED BY ` + idx)
	}
	b.WriteString(postJoins + ` WHERE p.merged_into_id IS NULL`)
	if len(p.StatusKeys) > 0 {
		b.WriteString(` AND p.status_key IN (` + fmtIn(len(p.StatusKeys)) + `)`)
		for _, k := range p.StatusKeys {
			args = append(args, k)
		}
	}
	if len(p.StatusKinds) > 0 {
		b.WriteString(` AND p.status IN (` + fmtIn(len(p.StatusKinds)) + `)`)
		for _, k := range p.StatusKinds {
			args = append(args, k)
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
	if len(p.ExcludeIDs) > 0 && p.Sort != "new" && p.Sort != "updated" {
		b.WriteString(` AND p.id NOT IN (` + fmtIn(len(p.ExcludeIDs)) + `)`)
		for _, id := range p.ExcludeIDs {
			args = append(args, id)
		}
	}
	switch p.Sort {
	case "trending":
		b.WriteString(` ORDER BY COALESCE(tv.rc, 0) DESC, p.vote_count DESC, p.id DESC LIMIT ?`)
	case "updated":
		b.WriteString(` ORDER BY p.updated_at DESC, p.id DESC LIMIT ?`)
	case "new":
		if p.AfterID > 0 {
			b.WriteString(` AND (p.created_at < ? OR (p.created_at = ? AND p.id < ?))`)
			args = append(args, p.AfterCreatedAt, p.AfterCreatedAt, p.AfterID)
		}
		b.WriteString(` ORDER BY p.created_at DESC, p.id DESC LIMIT ?`)
	default:
		if len(p.ExcludeIDs) == 0 && p.AfterID > 0 {
			b.WriteString(` AND (p.vote_count < ? OR (p.vote_count = ? AND p.id < ?))`)
			args = append(args, p.AfterVotes, p.AfterVotes, p.AfterID)
		}
		b.WriteString(` ORDER BY p.vote_count DESC, p.id DESC LIMIT ?`)
	}
	args = append(args, p.Limit)
	return s.queryPosts(ctx, s.DB, b.String(), args...)
}

func (s *Store) listTrendingUnfiltered(ctx context.Context, p ListParams) ([]PostSummary, error) {
	var b strings.Builder
	var args []any
	appendPostSelect(&b, &args, p.ViewerID, p.IncludeResponse)
	b.WriteString(` FROM (SELECT post_id, COUNT(*) AS rc FROM votes WHERE created_at >= ? GROUP BY post_id) tv JOIN posts p ON p.id = tv.post_id` + postJoins + ` WHERE p.merged_into_id IS NULL`)
	args = append(args, p.TrendingSince)
	if len(p.ExcludeIDs) > 0 {
		b.WriteString(` AND p.id NOT IN (` + fmtIn(len(p.ExcludeIDs)) + `)`)
		for _, id := range p.ExcludeIDs {
			args = append(args, id)
		}
	}
	b.WriteString(` ORDER BY tv.rc DESC, p.vote_count DESC, p.id DESC LIMIT ?`)
	args = append(args, p.Limit)
	out, err := s.queryPosts(ctx, s.DB, b.String(), args...)
	if err != nil || len(out) >= p.Limit {
		return out, err
	}
	exclude := append(slices.Clone(p.ExcludeIDs), make([]int64, 0, len(out))...)
	for _, r := range out {
		exclude = append(exclude, r.ID)
	}
	var fb strings.Builder
	var fargs []any
	appendPostSelect(&fb, &fargs, p.ViewerID, p.IncludeResponse)
	fb.WriteString(` FROM posts p INDEXED BY posts_votes` + postJoins + ` WHERE p.merged_into_id IS NULL`)
	if len(exclude) > 0 {
		fb.WriteString(` AND p.id NOT IN (` + fmtIn(len(exclude)) + `)`)
		for _, id := range exclude {
			fargs = append(fargs, id)
		}
	}
	fb.WriteString(` ORDER BY p.vote_count DESC, p.id DESC LIMIT ?`)
	fargs = append(fargs, p.Limit-len(out))
	rest, err := s.queryPosts(ctx, s.DB, fb.String(), fargs...)
	return append(out, rest...), err
}

func (s *Store) CountPostsByStage(ctx context.Context) (map[string]int64, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT kind, COALESCE(SUM(post_count), 0) FROM statuses GROUP BY kind`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]int64{}
	for rows.Next() {
		var k string
		var n int64
		if err := rows.Scan(&k, &n); err != nil {
			return nil, err
		}
		out[k] = n
	}
	return out, rows.Err()
}

func (s *Store) SimilarPosts(ctx context.Context, text string, limit int, viewerID int64) ([]PostSummary, error) {
	match := FTSQuery(text, true)
	if match == "" {
		return []PostSummary{}, nil
	}
	var b strings.Builder
	var args []any
	appendPostSelect(&b, &args, viewerID, false)
	b.WriteString(` FROM posts_fts f JOIN posts p ON p.id = f.rowid` + postJoins + ` WHERE posts_fts MATCH ? AND p.merged_into_id IS NULL ORDER BY bm25(posts_fts, 3.0, 1.0), p.vote_count DESC LIMIT ?`)
	return s.queryPosts(ctx, s.DB, b.String(), append(args, match, limit)...)
}

func (s *Store) ListSubmittedPosts(ctx context.Context, userID int64, limit int) ([]PostSummary, error) {
	var b strings.Builder
	var args []any
	appendPostSelect(&b, &args, userID, false)
	b.WriteString(` FROM posts p` + postJoins + ` WHERE p.author_id = ? AND p.merged_into_id IS NULL ORDER BY p.id DESC LIMIT ?`)
	return s.queryPosts(ctx, s.DB, b.String(), append(args, userID, limit)...)
}

func (s *Store) ListVotedPosts(ctx context.Context, userID int64, limit int) ([]PostSummary, error) {
	return s.queryPosts(ctx, s.DB, `SELECT p.id, p.title, COALESCE(p.status_key, p.status), COALESCE(st.name, ''), p.status,
		p.vote_count, p.comment_count, p.created_at, COALESCE(a.name, ''), 1,
		EXISTS (SELECT 1 FROM post_follows f WHERE f.post_id = p.id AND f.user_id = ?),
		p.category_id, COALESCE(c.slug, ''), COALESCE(c.name, ''), p.updated_at, ''
		FROM votes v JOIN posts p ON p.id = v.post_id`+postJoins+` WHERE v.user_id = ? AND p.merged_into_id IS NULL ORDER BY v.created_at DESC, p.id DESC LIMIT ?`, userID, userID, limit)
}

func (s *Store) WaitingIdeas(ctx context.Context, viewerID int64, limit int) ([]PostSummary, error) {
	var b strings.Builder
	var args []any
	appendPostSelect(&b, &args, viewerID, false)
	b.WriteString(` FROM posts p` + postJoins + ` WHERE p.merged_into_id IS NULL AND p.status = 'open' AND p.response = '' ORDER BY p.created_at, p.id LIMIT ?`)
	return s.queryPosts(ctx, s.DB, b.String(), append(args, limit)...)
}

func (s *Store) queryPosts(ctx context.Context, q Queryer, query string, args ...any) ([]PostSummary, error) {
	return queryRows(ctx, q, func(r scannable) (PostSummary, error) {
		var p PostSummary
		return p, r.Scan(&p.ID, &p.Title, &p.StatusKey, &p.StatusName, &p.StatusKind,
			&p.VoteCount, &p.CommentCount, &p.CreatedAt, &p.AuthorName, &p.Voted, &p.IsFollowing,
			&p.CategoryID, &p.CategorySlug, &p.CategoryName, &p.UpdatedAt, &p.Response)
	}, query, args...)
}

type ActivityCounts struct{ Ideas, Votes, Comments, Members int64 }

func (s *Store) ActivityBetween(ctx context.Context, from, to int64) (ActivityCounts, error) {
	var c ActivityCounts
	err := s.DB.QueryRowContext(ctx, `SELECT
		(SELECT COUNT(*) FROM posts WHERE merged_into_id IS NULL AND created_at >= ? AND created_at < ?),
		(SELECT COUNT(*) FROM votes v JOIN posts p ON p.id = v.post_id WHERE p.merged_into_id IS NULL AND v.created_at >= ? AND v.created_at < ?),
		(SELECT COUNT(*) FROM comments c JOIN posts p ON p.id = c.post_id WHERE p.merged_into_id IS NULL AND c.created_at >= ? AND c.created_at < ?),
		(SELECT COUNT(*) FROM users WHERE created_at >= ? AND created_at < ?)`,
		from, to, from, to, from, to, from, to).Scan(&c.Ideas, &c.Votes, &c.Comments, &c.Members)
	return c, err
}

func (s *Store) WeeklyActivity(ctx context.Context, to int64, weeks int) (votes, ideas []int64, err error) {
	from := to - int64(weeks)*7*86400
	votes, ideas = make([]int64, weeks), make([]int64, weeks)
	fill := func(query string, dst []int64) error {
		rows, err := s.DB.QueryContext(ctx, query, from, from, to)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var w, n int64
			if err := rows.Scan(&w, &n); err != nil {
				return err
			}
			if w >= 0 && w < int64(weeks) {
				dst[w] = n
			}
		}
		return rows.Err()
	}
	if err := fill(`SELECT CAST((v.created_at - ?) / 604800 AS INTEGER), COUNT(*) FROM votes v JOIN posts p ON p.id = v.post_id WHERE p.merged_into_id IS NULL AND v.created_at >= ? AND v.created_at < ? GROUP BY 1`, votes); err != nil {
		return nil, nil, err
	}
	if err := fill(`SELECT CAST((created_at - ?) / 604800 AS INTEGER), COUNT(*) FROM posts WHERE merged_into_id IS NULL AND created_at >= ? AND created_at < ? GROUP BY 1`, ideas); err != nil {
		return nil, nil, err
	}
	return votes, ideas, nil
}
