package service_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"wada-feedback/internal/service"
)

func TestEditCommentWindow(t *testing.T) {
	svc, fm := newTestService(t)
	ctx := context.Background()
	admin := signIn(t, svc, fm, "boss@acme.com")
	lan := signIn(t, svc, fm, "lan@example.com")
	p, _ := svc.CreatePost(ctx, lan, service.CreatePostInput{Title: "Dark mode"})
	c, err := svc.CreateComment(ctx, lan, p.ID, "Teh typo", nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.EditComment(ctx, admin, c.ID, "Hijack"); !errors.Is(err, service.ErrForbidden) {
		t.Fatalf("others must not edit: %v", err)
	}
	if _, err := svc.EditComment(ctx, lan, c.ID, "   "); err == nil {
		t.Fatal("empty edit accepted")
	}
	got, err := svc.EditComment(ctx, lan, c.ID, "The typo, fixed")
	if err != nil || got.Body != "The typo, fixed" || got.EditedAt == nil {
		t.Fatalf("edit: %+v err=%v", got, err)
	}
	page, _ := svc.ListComments(ctx, p.ID, 0)
	if len(page.Comments) != 1 || page.Comments[0].EditedAt == nil || page.Comments[0].Body != "The typo, fixed" {
		t.Fatalf("listed = %+v", page.Comments)
	}

	later := time.Now().Add(service.CommentEditWindow + time.Minute)
	svc.Now = func() time.Time { return later }
	if _, err := svc.EditComment(ctx, lan, c.ID, "Too late"); !errors.Is(err, service.ErrCommentEditClosed) {
		t.Fatalf("after window: %v", err)
	}
}
