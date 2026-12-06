package service

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"testing"

	"wada-feedback/internal/store"
	"wada-feedback/internal/store/db"
)

// One malformed notification row must not stop the rest of the audience from
// being told. A trigger makes the first insert fail deterministically.
func TestCreateStatusNotificationsContinuesAfterOneFailure(t *testing.T) {
	ctx := context.Background()
	st, err := store.Open(ctx, ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	svc := New(st, nil, Options{}, slog.New(slog.NewTextHandler(io.Discard, nil)))

	if _, err := st.DB.ExecContext(ctx, `
		INSERT INTO users (id, email) VALUES
			(1, 'author@example.com'), (2, 'voter@example.com'),
			(3, 'follower@example.com'), (4, 'other@example.com');
		INSERT INTO posts (id, author_id, title) VALUES (10, 1, 'Export reports to CSV');
		INSERT INTO votes (post_id, user_id) VALUES (10, 2), (10, 4);
		INSERT INTO post_follows (post_id, user_id) VALUES (10, 3);`); err != nil {
		t.Fatal(err)
	}

	ids, err := st.ListStatusNotificationUserIDs(ctx, 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(ids) != 4 {
		t.Fatalf("audience = %v, want four users", ids)
	}

	// Fail the first insert in the exact order the service will see.
	if _, err := st.DB.ExecContext(ctx, fmt.Sprintf(`
		CREATE TRIGGER fail_one_notification BEFORE INSERT ON notifications
		WHEN NEW.user_id = %d
		BEGIN SELECT RAISE(ABORT, 'boom'); END;`, ids[0])); err != nil {
		t.Fatal(err)
	}

	svc.createStatusNotifications(ctx, &User{ID: 999}, 10, db.Status{Slug: "planned", Kind: "planned"})

	for _, id := range ids[1:] {
		n, err := st.CountUnreadNotifications(ctx, id)
		if err != nil {
			t.Fatal(err)
		}
		if n != 1 {
			t.Fatalf("user %d got %d notifications after one insert failed, want 1", id, n)
		}
	}
}
