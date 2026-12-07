package store

import (
	"context"
	"io/fs"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

// Migrations are plain, ordered .sql files: no runner headers and no down files.
func TestMigrationsArePlainOrderedSQL(t *testing.T) {
	entries, err := fs.ReadDir(migrations, "migrations")
	if err != nil {
		t.Fatal(err)
	}
	name := regexp.MustCompile(`^(\d{5})_[a-z0-9_]+\.sql$`)
	prev := -1
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		m := name.FindStringSubmatch(e.Name())
		if m == nil {
			t.Fatalf("%s does not match NNNNN_name.sql", e.Name())
		}
		n, err := strconv.Atoi(m[1])
		if err != nil || n <= prev {
			t.Fatalf("%s is not after the previous migration (%05d)", e.Name(), prev)
		}
		prev = n

		raw, err := fs.ReadFile(migrations, "migrations/"+e.Name())
		if err != nil {
			t.Fatal(err)
		}
		lower := strings.ToLower(string(raw))
		for _, banned := range []string{"-- +goose", "-- +migrate"} {
			if strings.Contains(lower, banned) {
				t.Fatalf("%s contains a migration-runner header %q", e.Name(), banned)
			}
		}
	}
}

// SQLite is deliberately limited to one connection; see store.Open.
func TestOneSQLiteConnection(t *testing.T) {
	st, err := Open(context.Background(), ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	if got := st.DB.Stats().MaxOpenConnections; got != 1 {
		t.Fatalf("MaxOpenConnections = %d, want 1", got)
	}
}
