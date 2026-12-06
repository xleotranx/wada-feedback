package service_test

import (
	"context"
	"errors"
	"fmt"
	"math"
	"testing"
	"time"

	"wada-feedback/internal/service"
)

// A seen-id cursor belongs to sort=top. Passing it to sort=new used to skip
// the ExcludeIDs field in the store and silently return page one again.
func TestListPostsRejectsCursorFromAnotherSort(t *testing.T) {
	svc, fm := newTestService(t)
	ctx := context.Background()
	admin := signIn(t, svc, fm, "boss@acme.com")
	for i := 0; i < 21; i++ {
		if _, err := svc.CreatePost(ctx, admin, service.CreatePostInput{
			Title: fmt.Sprintf("Cursor test idea %02d", i),
		}); err != nil {
			t.Fatal(err)
		}
	}
	top, err := svc.ListPosts(ctx, admin, service.ListInput{})
	if err != nil || top.NextCursor == "" {
		t.Fatalf("top page: cursor=%q err=%v", top.NextCursor, err)
	}
	_, err = svc.ListPosts(ctx, admin, service.ListInput{Sort: "new", Cursor: top.NextCursor})
	assertCode(t, err, "invalid_cursor")
}

func TestListPostsRejectsZeroCursor(t *testing.T) {
	svc, fm := newTestService(t)
	ctx := context.Background()
	admin := signIn(t, svc, fm, "boss@acme.com")

	if _, err := svc.ListPosts(ctx, admin, service.ListInput{Sort: "new", Cursor: "0"}); err == nil {
		t.Fatal("sort=new accepted cursor 0")
	} else {
		assertCode(t, err, "invalid_cursor")
	}
	if _, err := svc.ListPosts(ctx, admin, service.ListInput{Cursor: "1:0"}); err == nil {
		t.Fatal("sort=top accepted legacy cursor with id 0")
	} else {
		assertCode(t, err, "invalid_cursor")
	}
}

// sort=new used to order by id, so CSV-imported ideas with old dates appeared
// above genuinely new ones. It must page by (created_at, id) instead.
func TestListPostsNewOrdersByCreatedAt(t *testing.T) {
	fm := &fakeMail{}
	svc, st := newTestServiceWithStore(t, fm)
	ctx := context.Background()
	admin := signIn(t, svc, fm, "boss@acme.com")

	base := time.Now().Add(-30 * 24 * time.Hour).Unix()
	var want []int64
	for i := 0; i < 25; i++ {
		created := base - int64(i)
		var id int64
		if err := st.DB.QueryRowContext(ctx,
			`INSERT INTO posts (author_id, title, created_at, updated_at) VALUES (?, ?, ?, ?) RETURNING id`,
			admin.ID, fmt.Sprintf("Imported idea %02d", i), created, created).Scan(&id); err != nil {
			t.Fatal(err)
		}
		want = append(want, id)
	}

	var seen []int64
	cursor := ""
	for page := 0; ; page++ {
		if page > 5 {
			t.Fatal("pagination did not terminate")
		}
		res, err := svc.ListPosts(ctx, admin, service.ListInput{Sort: "new", Cursor: cursor})
		if err != nil {
			t.Fatal(err)
		}
		for _, p := range res.Posts {
			seen = append(seen, p.ID)
		}
		if res.NextCursor == "" {
			break
		}
		cursor = res.NextCursor
	}
	if fmt.Sprint(seen) != fmt.Sprint(want) {
		t.Fatalf("sort=new order = %v, want creation order %v", seen, want)
	}
}

func TestCreatePostHourlyLimit(t *testing.T) {
	svc, fm := newTestService(t)
	ctx := context.Background()
	now := time.Now()
	svc.Now = func() time.Time { return now }
	lan := signIn(t, svc, fm, "lan@example.com")

	for i := 0; i < 10; i++ {
		if _, err := svc.CreatePost(ctx, lan, service.CreatePostInput{
			Title: fmt.Sprintf("Rate limit idea %02d", i),
		}); err != nil {
			t.Fatalf("post %d: %v", i, err)
		}
	}
	_, err := svc.CreatePost(ctx, lan, service.CreatePostInput{Title: "One idea too many"})
	assertCode(t, err, "too_many_posts")
}

func TestListPostsKeepsLegacyCursorShape(t *testing.T) {
	svc, fm := newTestService(t)
	ctx := context.Background()
	admin := signIn(t, svc, fm, "boss@acme.com")
	for i := 0; i < 45; i++ {
		if _, err := svc.CreatePost(ctx, admin, service.CreatePostInput{
			Title: fmt.Sprintf("Legacy cursor idea %02d", i),
		}); err != nil {
			t.Fatal(err)
		}
	}
	first, err := svc.ListPosts(ctx, admin, service.ListInput{})
	if err != nil || len(first.Posts) != 20 || first.NextCursor == "" {
		t.Fatalf("first page: %d posts cursor=%q err=%v", len(first.Posts), first.NextCursor, err)
	}
	// A cursor issued before the seen-id format: votes:id of the last row.
	last := first.Posts[len(first.Posts)-1]
	second, err := svc.ListPosts(ctx, admin, service.ListInput{
		Cursor: fmt.Sprintf("%d:%d", last.Votes, last.ID),
	})
	if err != nil || len(second.Posts) != 20 || second.NextCursor == "" {
		t.Fatalf("second page: %d posts cursor=%q err=%v", len(second.Posts), second.NextCursor, err)
	}
	third, err := svc.ListPosts(ctx, admin, service.ListInput{Cursor: second.NextCursor})
	if err != nil || len(third.Posts) != 5 {
		t.Fatalf("third page: %d posts err=%v", len(third.Posts), err)
	}
	seen := map[int64]bool{}
	for _, p := range append(append(first.Posts, second.Posts...), third.Posts...) {
		if seen[p.ID] {
			t.Fatalf("post %d repeated after a legacy cursor", p.ID)
		}
		seen[p.ID] = true
	}
	if len(seen) != 45 {
		t.Fatalf("paged %d of 45 posts", len(seen))
	}
}

func TestMemberMutationsRejectNilUser(t *testing.T) {
	svc, _ := newTestService(t)
	ctx := context.Background()
	if _, err := svc.CreatePost(ctx, nil, service.CreatePostInput{Title: "Nil author idea"}); !errors.Is(err, service.ErrUnauthorized) {
		t.Fatalf("create: %v", err)
	}
	if _, err := svc.UpdatePost(ctx, nil, 1, service.UpdatePostInput{Title: "Nil editor idea"}); !errors.Is(err, service.ErrUnauthorized) {
		t.Fatalf("update: %v", err)
	}
	if _, err := svc.ToggleVote(ctx, nil, 1); !errors.Is(err, service.ErrUnauthorized) {
		t.Fatalf("vote: %v", err)
	}
	if _, err := svc.CreateComment(ctx, nil, 1, "hi", nil); !errors.Is(err, service.ErrUnauthorized) {
		t.Fatalf("comment: %v", err)
	}
	if err := svc.DeletePost(ctx, nil, 1); !errors.Is(err, service.ErrUnauthorized) {
		t.Fatalf("delete post: %v", err)
	}
	if err := svc.DeleteComment(ctx, nil, 1); !errors.Is(err, service.ErrUnauthorized) {
		t.Fatalf("delete comment: %v", err)
	}
	if _, err := svc.UserActivity(ctx, nil); !errors.Is(err, service.ErrUnauthorized) {
		t.Fatalf("activity: %v", err)
	}
}

func TestMergePostSaturatesVoteTotal(t *testing.T) {
	mail := &fakeMail{}
	svc, st := newTestServiceWithStore(t, mail)
	ctx := context.Background()
	admin := signIn(t, svc, mail, "boss@acme.com")
	minh := signIn(t, svc, mail, "minh@example.com")
	target, err := svc.CreatePost(ctx, admin, service.CreatePostInput{Title: "Maximum target"})
	if err != nil {
		t.Fatal(err)
	}
	source, err := svc.CreatePost(ctx, minh, service.CreatePostInput{Title: "Small source"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.DB.ExecContext(ctx, `UPDATE posts SET vote_count = ? WHERE id = ?`, int64(math.MaxInt64), target.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.MergePost(ctx, admin, source.ID, target.ID); err != nil {
		t.Fatal(err)
	}
	got, err := svc.GetPost(ctx, admin, target.ID)
	if err != nil || got.Votes != math.MaxInt64 {
		t.Fatalf("merged votes = %+v err=%v, want %d", got, err, int64(math.MaxInt64))
	}
}
