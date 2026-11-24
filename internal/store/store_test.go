package store

import (
	"context"
	"database/sql"
	"io/fs"
	"path/filepath"
	"testing"
)

// A database created before the goose -> schema_migrations switch already has
// migration 00001 in place; Open must adopt that ledger, not replay the init SQL.
func TestOpenAdoptsGooseLedger(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "legacy.db")

	raw, err := fs.ReadFile(migrations, "migrations/00001_init.sql")
	if err != nil {
		t.Fatal(err)
	}
	legacy, err := sql.Open("sqlite", "file:"+path)
	if err != nil {
		t.Fatal(err)
	}
	for _, stmt := range []string{
		string(raw),
		`CREATE TABLE goose_db_version (
			id INTEGER PRIMARY KEY, version_id INTEGER NOT NULL,
			is_applied INTEGER NOT NULL, tstamp TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP)`,
		`INSERT INTO goose_db_version (version_id, is_applied) VALUES (0, 1), (1, 1)`,
		`INSERT INTO users (email, name) VALUES ('lan@example.com', 'Lan')`,
	} {
		if _, err := legacy.ExecContext(ctx, stmt); err != nil {
			t.Fatalf("legacy setup: %v", err)
		}
	}
	if err := legacy.Close(); err != nil {
		t.Fatal(err)
	}

	st, err := Open(ctx, path)
	if err != nil {
		t.Fatalf("open legacy db: %v", err)
	}
	defer st.Close()

	var versions int
	if err := st.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM schema_migrations`).Scan(&versions); err != nil {
		t.Fatal(err)
	}
	if versions != 2 {
		t.Fatalf("schema_migrations has %d rows, want 2 (00001 adopted + 00002 applied)", versions)
	}
	// 00002 ran, and the pre-existing row survived.
	var notify int64
	if err := st.DB.QueryRowContext(ctx, `SELECT notify_status FROM users WHERE email = 'lan@example.com'`).Scan(&notify); err != nil || notify != 1 {
		t.Fatalf("legacy user: notify=%d err=%v", notify, err)
	}
}
