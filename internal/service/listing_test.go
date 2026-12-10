package service_test

import (
	"context"
	"testing"

	"wada-feedback/internal/service"
)

func titles(ps []service.Post) []string {
	out := make([]string, len(ps))
	for i, p := range ps {
		out[i] = p.Title
	}
	return out
}

// "Mine" lists ideas the viewer wrote or voted for — nobody else's.
func TestListMine(t *testing.T) {
	svc, fm := newTestService(t)
	ctx := context.Background()
	lan := signIn(t, svc, fm, "lan@example.com")
	huy := signIn(t, svc, fm, "huy@example.com")

	own, _ := svc.CreatePost(ctx, lan, service.CreatePostInput{Title: "Lan's own idea"})
	voted, _ := svc.CreatePost(ctx, huy, service.CreatePostInput{Title: "Huy idea Lan voted for"})
	_, _ = svc.CreatePost(ctx, huy, service.CreatePostInput{Title: "Huy idea nobody voted"})
	if _, err := svc.ToggleVote(ctx, lan, voted.ID); err != nil {
		t.Fatal(err)
	}

	page, err := svc.ListPosts(ctx, lan, service.ListInput{Sort: "new", Mine: true})
	if err != nil {
		t.Fatal(err)
	}
	got := titles(page.Posts)
	if len(got) != 2 || got[0] != voted.Title || got[1] != own.Title {
		t.Fatalf("mine = %v", got)
	}

	anon, err := svc.ListPosts(ctx, nil, service.ListInput{Mine: true})
	if err != nil || len(anon.Posts) != 0 {
		t.Fatalf("anonymous mine = %v, %v", anon, err)
	}
}

// Trending ranks recent votes above an older, larger total.
func TestListTrending(t *testing.T) {
	ctx := context.Background()
	fmail := &fakeMail{}
	svc, st := newTestServiceWithStore(t, fmail)

	var users []*service.User
	for _, e := range []string{"a@example.com", "b@example.com", "c@example.com"} {
		users = append(users, signIn(t, svc, fmail, e))
	}
	old, _ := svc.CreatePost(ctx, users[0], service.CreatePostInput{Title: "Old favourite"})
	hot, _ := svc.CreatePost(ctx, users[0], service.CreatePostInput{Title: "Hot this week"})
	for _, u := range users[1:] {
		if _, err := svc.ToggleVote(ctx, u, old.ID); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := svc.ToggleVote(ctx, users[1], hot.ID); err != nil {
		t.Fatal(err)
	}
	// The old favourite's votes (including the author's own) happened a month ago.
	if _, err := st.DB.ExecContext(ctx, `UPDATE votes SET created_at = unixepoch() - 30*86400 WHERE post_id = ?`, old.ID); err != nil {
		t.Fatal(err)
	}

	top, err := svc.ListPosts(ctx, nil, service.ListInput{Sort: "top"})
	if err != nil {
		t.Fatal(err)
	}
	if titles(top.Posts)[0] != old.Title {
		t.Fatalf("top = %v", titles(top.Posts))
	}
	trend, err := svc.ListPosts(ctx, nil, service.ListInput{Sort: "trending"})
	if err != nil {
		t.Fatal(err)
	}
	if got := titles(trend.Posts); got[0] != hot.Title || got[1] != old.Title {
		t.Fatalf("trending = %v", got)
	}
}

// Admins can tidy any idea at any stage; members still only their own open ones.
func TestAdminEditsAnyIdea(t *testing.T) {
	svc, fm := newTestService(t)
	ctx := context.Background()
	admin := signIn(t, svc, fm, "boss@acme.com")
	lan := signIn(t, svc, fm, "lan@example.com")
	minh := signIn(t, svc, fm, "minh@example.com")
	p, _ := svc.CreatePost(ctx, lan, service.CreatePostInput{Title: "dakr mode pls"})
	if _, _, err := setStatus(svc, ctx, admin, p.ID, service.StatusPlanned, "Soon"); err != nil {
		t.Fatal(err)
	}
	got, err := svc.UpdatePost(ctx, admin, p.ID, service.UpdatePostInput{Title: "Dark mode"})
	if err != nil || got.Title != "Dark mode" || got.Response != "Soon" {
		t.Fatalf("admin edit = %+v, %v", got, err)
	}
	if _, err := svc.UpdatePost(ctx, minh, p.ID, service.UpdatePostInput{Title: "Hijack"}); err == nil {
		t.Fatal("another member must not edit")
	}
}

func TestBulkSetStatusKeepsResponses(t *testing.T) {
	svc, fm := newTestService(t)
	ctx := context.Background()
	admin := signIn(t, svc, fm, "boss@acme.com")
	lan := signIn(t, svc, fm, "lan@example.com")
	a, _ := svc.CreatePost(ctx, lan, service.CreatePostInput{Title: "Idea A"})
	b, _ := svc.CreatePost(ctx, lan, service.CreatePostInput{Title: "Idea B"})
	if _, _, err := setStatus(svc, ctx, admin, a.ID, service.StatusOpen, "Keep me"); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.BulkSetStatus(ctx, lan, []int64{a.ID}, service.StatusPlanned); err == nil {
		t.Fatal("members must not bulk-update")
	}
	res, err := svc.BulkSetStatus(ctx, admin, []int64{a.ID, b.ID, 999999, a.ID}, service.StatusPlanned)
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Updated) != 2 || len(res.Failed) != 1 || res.Failed[0] != 999999 {
		t.Fatalf("result = %+v", res)
	}
	got, _ := svc.GetPost(ctx, admin, a.ID)
	if got.Status != service.StatusPlanned || got.Response != "Keep me" {
		t.Fatalf("idea A = %s %q", got.Status, got.Response)
	}
}

func TestInsights(t *testing.T) {
	svc, fm := newTestService(t)
	ctx := context.Background()
	admin := signIn(t, svc, fm, "boss@acme.com")
	lan := signIn(t, svc, fm, "lan@example.com")
	a, _ := svc.CreatePost(ctx, lan, service.CreatePostInput{Title: "Waiting idea"})
	b, _ := svc.CreatePost(ctx, lan, service.CreatePostInput{Title: "Answered idea"})
	if _, err := svc.ToggleVote(ctx, admin, b.ID); err != nil {
		t.Fatal(err)
	}
	if _, _, err := setStatus(svc, ctx, admin, b.ID, service.StatusOpen, "Thanks!"); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Insights(ctx, lan); err == nil {
		t.Fatal("members must not see insights")
	}
	in, err := svc.Insights(ctx, admin)
	if err != nil {
		t.Fatal(err)
	}
	if in.Current.Ideas != 2 || in.Current.Members != 2 || in.Previous.Ideas != 0 {
		t.Fatalf("counts = %+v / %+v", in.Current, in.Previous)
	}
	if len(in.WeeklyVotes) != 12 || in.WeeklyIdeas[11] != 2 || in.WeeklyVotes[11] != in.Current.Votes {
		t.Fatalf("weekly = %v %v (votes %d)", in.WeeklyIdeas, in.WeeklyVotes, in.Current.Votes)
	}
	if len(in.Waiting) != 1 || in.Waiting[0].ID != a.ID {
		t.Fatalf("waiting = %v", titles(in.Waiting))
	}
	if len(in.TopOpen) != 2 || in.TopOpen[0].ID != b.ID {
		t.Fatalf("top open = %v", titles(in.TopOpen))
	}
}
