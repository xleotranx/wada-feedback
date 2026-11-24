// Package store owns the SQLite database: opening, migrations, transactions,
// sqlc-generated queries (package db) and a few hand-written dynamic queries.
package store

import (
	"context"
	"database/sql"
	"embed"
	"fmt"
	"io/fs"
	"log/slog"
	"slices"
	"strings"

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
		dsn = "file:" + path + "?" + pragmas +
			"&_pragma=journal_mode(WAL)&_pragma=synchronous(NORMAL)"
	}
	sqlDB, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, err
	}
	// Single connection prevents SQLITE_BUSY on concurrent writes (and keeps :memory: intact).
	sqlDB.SetMaxOpenConns(1)
	if err := sqlDB.PingContext(ctx); err != nil {
		sqlDB.Close()
		return nil, err
	}
	if err := migrate(ctx, sqlDB); err != nil {
		sqlDB.Close()
		return nil, err
	}
	return &Store{DB: sqlDB, Queries: db.New(sqlDB)}, nil
}

func migrate(ctx context.Context, sqlDB *sql.DB) error {
	if _, err := sqlDB.ExecContext(ctx, `CREATE TABLE IF NOT EXISTS schema_migrations (
		version    TEXT    PRIMARY KEY,
		applied_at INTEGER NOT NULL DEFAULT (unixepoch())
	)`); err != nil {
		return fmt.Errorf("create schema_migrations: %w", err)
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
	if err := adoptGooseLedger(ctx, sqlDB, files); err != nil {
		return err
	}
	for _, name := range files {
		var exists int
		if err := sqlDB.QueryRowContext(ctx, `SELECT COUNT(*) FROM schema_migrations WHERE version = ?`, name).Scan(&exists); err != nil {
			return err
		}
		if exists > 0 {
			continue
		}
		raw, err := fs.ReadFile(migrations, "migrations/"+name)
		if err != nil {
			return err
		}
		tx, err := sqlDB.BeginTx(ctx, nil)
		if err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, string(raw)); err != nil {
			_ = tx.Rollback()
			return fmt.Errorf("migrate %s: %w", name, err)
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO schema_migrations (version) VALUES (?)`, name); err != nil {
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

// adoptGooseLedger claims the migrations a pre-schema_migrations database already ran.
// Without it the first migration replays and fails on "table users already exists".
func adoptGooseLedger(ctx context.Context, sqlDB *sql.DB, files []string) error {
	var recorded int
	if err := sqlDB.QueryRowContext(ctx, `SELECT COUNT(*) FROM schema_migrations`).Scan(&recorded); err != nil || recorded > 0 {
		return err
	}
	rows, err := sqlDB.QueryContext(ctx, `SELECT version_id FROM goose_db_version WHERE is_applied = 1`)
	if err != nil {
		return nil // no goose ledger: a fresh database, migrate normally
	}
	defer rows.Close()
	done := map[string]bool{}
	for rows.Next() {
		var v int64
		if err := rows.Scan(&v); err != nil {
			return err
		}
		done[fmt.Sprintf("%05d", v)] = true
	}
	if err := rows.Err(); err != nil {
		return err
	}
	for _, name := range files {
		if prefix, _, _ := strings.Cut(name, "_"); done[prefix] {
			if _, err := sqlDB.ExecContext(ctx, `INSERT INTO schema_migrations (version) VALUES (?)`, name); err != nil {
				return fmt.Errorf("adopt migration %s: %w", name, err)
			}
			slog.Info("adopted legacy migration", "version", name)
		}
	}
	return nil
}

func (s *Store) Close() error { return s.DB.Close() }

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
	Status       string
	VoteCount    int64
	CommentCount int64
	CreatedAt    int64
	AuthorName   string
	Voted        bool
}

type ListParams struct {
	Sort     string   // "top" (default) or "new"
	Statuses []string // empty = any
	Query    string   // full-text search; empty = none
	AfterID  int64    // cursor for sort=new: only posts with id < AfterID
	Offset   int      // for sort=top
	Limit    int
	ViewerID int64 // 0 = anonymous
}

func (s *Store) ListPosts(ctx context.Context, p ListParams) ([]PostSummary, error) {
	var (
		b    strings.Builder
		args []any
	)
	b.WriteString(`SELECT p.id, p.title, p.status, p.vote_count, p.comment_count, p.created_at,
		COALESCE(a.name, ''),
		EXISTS (SELECT 1 FROM votes v WHERE v.post_id = p.id AND v.user_id = ?)
		FROM posts p JOIN users a ON a.id = p.author_id`)
	args = append(args, p.ViewerID)

	match := FTSQuery(p.Query, false)
	if match != "" {
		b.WriteString(` JOIN posts_fts f ON f.rowid = p.id AND posts_fts MATCH ?`)
		args = append(args, match)
	} else if strings.TrimSpace(p.Query) != "" {
		return []PostSummary{}, nil // query had no searchable words
	}
	b.WriteString(` WHERE 1 = 1`)
	if len(p.Statuses) > 0 {
		b.WriteString(` AND p.status IN (?` + strings.Repeat(`, ?`, len(p.Statuses)-1) + `)`)
		for _, st := range p.Statuses {
			args = append(args, st)
		}
	}
	if p.Sort == "new" {
		if p.AfterID > 0 {
			b.WriteString(` AND p.id < ?`)
			args = append(args, p.AfterID)
		}
		b.WriteString(` ORDER BY p.id DESC LIMIT ?`)
		args = append(args, p.Limit)
	} else {
		b.WriteString(` ORDER BY p.vote_count DESC, p.id DESC LIMIT ? OFFSET ?`)
		args = append(args, p.Limit, p.Offset)
	}
	return s.queryPosts(ctx, b.String(), args...)
}

// SimilarPosts returns up to limit posts whose title/body best match text (any word).
func (s *Store) SimilarPosts(ctx context.Context, text string, limit int, viewerID int64) ([]PostSummary, error) {
	match := FTSQuery(text, true)
	if match == "" {
		return []PostSummary{}, nil
	}
	return s.queryPosts(ctx, `SELECT p.id, p.title, p.status, p.vote_count, p.comment_count, p.created_at,
		COALESCE(a.name, ''),
		EXISTS (SELECT 1 FROM votes v WHERE v.post_id = p.id AND v.user_id = ?)
		FROM posts_fts f
		JOIN posts p ON p.id = f.rowid
		JOIN users a ON a.id = p.author_id
		WHERE posts_fts MATCH ?
		ORDER BY bm25(posts_fts, 3.0, 1.0), p.vote_count DESC
		LIMIT ?`, viewerID, match, limit)
}

func (s *Store) queryPosts(ctx context.Context, query string, args ...any) ([]PostSummary, error) {
	rows, err := s.DB.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []PostSummary{}
	for rows.Next() {
		var p PostSummary
		if err := rows.Scan(&p.ID, &p.Title, &p.Status, &p.VoteCount, &p.CommentCount,
			&p.CreatedAt, &p.AuthorName, &p.Voted); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}
