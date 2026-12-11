package service_test

import (
	"context"
	"testing"

	"wada-feedback/internal/service"
)

// Every list surface that returns Post values must carry the viewer's follow
// state, the same as the idea detail. The board, similar ideas, roadmap and
// both activity lists use different summary queries.
func TestQCListSummariesCarryFollowState(t *testing.T) {
	svc, fm := newTestService(t)
	ctx := context.Background()
	boss := signIn(t, svc, fm, "boss@acme.com")
	lan := signIn(t, svc, fm, "lan@example.com")
	minh := signIn(t, svc, fm, "minh@example.com")

	p, err := svc.CreatePost(ctx, lan, service.CreatePostInput{Title: "List follow state"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.ToggleFollow(ctx, lan, p.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.ToggleFollow(ctx, minh, p.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.ToggleVote(ctx, minh, p.ID); err != nil {
		t.Fatal(err)
	}

	following := func(label string, posts []service.Post) {
		t.Helper()
		for _, got := range posts {
			if got.ID == p.ID {
				if !got.Following {
					t.Fatalf("%s: post %d says following=false", label, p.ID)
				}
				return
			}
		}
		t.Fatalf("%s: post %d missing", label, p.ID)
	}

	page, err := svc.ListPosts(ctx, minh, service.ListInput{Sort: "new"})
	if err != nil {
		t.Fatal(err)
	}
	following("board", page.Posts)

	similar, err := svc.SimilarPosts(ctx, minh, "follow state")
	if err != nil {
		t.Fatal(err)
	}
	following("similar", similar)

	activity, err := svc.UserActivity(ctx, minh)
	if err != nil {
		t.Fatal(err)
	}
	following("activity voted", activity.Voted)

	authorActivity, err := svc.UserActivity(ctx, lan)
	if err != nil {
		t.Fatal(err)
	}
	following("activity submitted", authorActivity.Submitted)

	if _, _, err := setStatus(svc, ctx, boss, p.ID, service.StatusPlanned, "Planned"); err != nil {
		t.Fatal(err)
	}
	roadmap, err := svc.Roadmap(ctx, minh)
	if err != nil {
		t.Fatal(err)
	}
	following("roadmap", roadmap.Planned)

	detail, err := svc.GetPost(ctx, minh, p.ID)
	if err != nil || !detail.Following {
		t.Fatalf("detail following=%v err=%v", detail != nil && detail.Following, err)
	}

	// A viewer who does not follow, and an anonymous viewer, must still see false.
	for _, viewer := range []*service.User{boss, nil} {
		page, err := svc.ListPosts(ctx, viewer, service.ListInput{Sort: "new"})
		if err != nil {
			t.Fatal(err)
		}
		for _, got := range page.Posts {
			if got.ID == p.ID && got.Following {
				t.Fatalf("viewer %v: unrelated post says following=true", viewer)
			}
		}
	}
}
