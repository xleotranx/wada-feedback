package store

import (
	"context"
	"strings"
	"testing"
)

func TestQCMigrationChecksum(t *testing.T) {
	st := qcOpen(t)
	ctx := context.Background()

	// An older database has no stored checksum; the next start backfills it.
	if _, err := st.DB.ExecContext(ctx, `UPDATE schema_migrations SET checksum = ''`); err != nil {
		t.Fatal(err)
	}
	if err := migrate(ctx, st.DB); err != nil {
		t.Fatalf("backfill checksum: %v", err)
	}

	// Editing an applied migration must stop startup instead of drifting.
	if _, err := st.DB.ExecContext(ctx, `UPDATE schema_migrations SET checksum = 'edited' WHERE version = '00001_init.sql'`); err != nil {
		t.Fatal(err)
	}
	err := migrate(ctx, st.DB)
	if err == nil || !strings.Contains(err.Error(), "changed after it was applied") {
		t.Fatalf("edited migration was accepted: %v", err)
	}
}
