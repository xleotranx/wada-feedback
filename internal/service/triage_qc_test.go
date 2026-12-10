package service_test

import (
	"context"
	"testing"

	"wada-feedback/internal/service"
)

// Buckets follow the immutable stage, so ideas in named statuses land in the
// same queue as the built-in ones, and merged duplicates never surface.
func TestTriageUsesStatusKindsAndHidesMerged(t *testing.T) {
	svc, fm := newTestService(t)
	ctx := context.Background()
	admin := signIn(t, svc, fm, "boss@acme.com")
	lan := signIn(t, svc, fm, "lan@example.com")
	minh := signIn(t, svc, fm, "minh@example.com")

	customOpen, err := svc.CreateStatus(ctx, admin, "Under review", service.KindOpen)
	if err != nil {
		t.Fatal(err)
	}
	customDone, err := svc.CreateStatus(ctx, admin, "Shipped", service.KindDone)
	if err != nil {
		t.Fatal(err)
	}

	fresh, err := svc.CreatePost(ctx, lan, service.CreatePostInput{Title: "Custom open idea"})
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := setStatus(svc, ctx, admin, fresh.ID, service.Status(customOpen.Slug), ""); err != nil {
		t.Fatal(err)
	}
	reply, err := svc.CreatePost(ctx, lan, service.CreatePostInput{Title: "Custom open with a comment"})
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := setStatus(svc, ctx, admin, reply.ID, service.Status(customOpen.Slug), ""); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.CreateComment(ctx, minh, reply.ID, "Any update?", nil); err != nil {
		t.Fatal(err)
	}
	ready, err := svc.CreatePost(ctx, lan, service.CreatePostInput{Title: "Custom done to announce"})
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := setStatus(svc, ctx, admin, ready.ID, service.Status(customDone.Slug), ""); err != nil {
		t.Fatal(err)
	}
	dupe, err := svc.CreatePost(ctx, lan, service.CreatePostInput{Title: "Duplicate of the fresh idea"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.MergePost(ctx, admin, dupe.ID, fresh.ID); err != nil {
		t.Fatal(err)
	}

	page, err := triage(svc, ctx, admin)
	if err != nil {
		t.Fatal(err)
	}
	has := func(bucket service.TriageBucket, id int64) bool {
		for _, p := range bucket.Posts {
			if p.ID == id {
				return true
			}
		}
		return false
	}
	if page.New.Count != 1 || !has(page.New, fresh.ID) {
		t.Fatalf("new = %+v, want only %d", page.New, fresh.ID)
	}
	if page.NeedsReply.Count != 1 || !has(page.NeedsReply, reply.ID) {
		t.Fatalf("needs reply = %+v, want only %d", page.NeedsReply, reply.ID)
	}
	if page.Ready.Count != 1 || !has(page.Ready, ready.ID) {
		t.Fatalf("ready = %+v, want only %d", page.Ready, ready.ID)
	}
	if has(page.New, dupe.ID) || has(page.Ready, dupe.ID) {
		t.Fatalf("merged duplicate %d surfaced in triage", dupe.ID)
	}
}
