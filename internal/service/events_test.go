package service_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"wada-feedback/internal/service"
)

func TestDecisionTimelineRecordsChanges(t *testing.T) {
	svc, fm := newTestService(t)
	ctx := context.Background()
	author := signIn(t, svc, fm, "lan@example.com")
	admin := signIn(t, svc, fm, "boss@acme.com")
	if _, err := svc.UpdateName(ctx, admin, "Boss"); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.UpdateName(ctx, author, "Lan"); err != nil {
		t.Fatal(err)
	}

	p, err := svc.CreatePost(ctx, author, service.CreatePostInput{Title: "Timeline idea"})
	if err != nil {
		t.Fatal(err)
	}
	page, err := svc.PostEvents(ctx, admin, p.ID)
	if err != nil || len(page.Events) != 1 {
		t.Fatalf("created events: %+v err=%v", page, err)
	}
	if e := page.Events[0]; e.Kind != "created" || e.ToStatus != "open" || e.ToKind != "open" || e.ActorName != "Lan" || !e.CreatedAt.Equal(p.CreatedAt) {
		t.Fatalf("created event: %+v (post created %v)", e, p.CreatedAt)
	}

	if _, _, err := setStatus(svc, ctx, admin, p.ID, service.StatusPlanned, "Soon"); err != nil {
		t.Fatal(err)
	}
	page, err = svc.PostEvents(ctx, admin, p.ID)
	if err != nil || len(page.Events) != 3 {
		t.Fatalf("status+response events: %+v err=%v", page, err)
	}
	if e := page.Events[1]; e.Kind != "status" || e.FromStatus != "open" || e.FromKind != "open" || e.ToStatus != "planned" || e.ToKind != "planned" || e.ActorName != "Boss" {
		t.Fatalf("status event: %+v", e)
	}
	if page.Events[2].Kind != "response" || page.Events[2].ActorName != "Boss" {
		t.Fatalf("response event: %+v", page.Events[2])
	}
	if page.Events[2].CreatedAt.Before(page.Events[1].CreatedAt) {
		t.Fatalf("events are out of order: %+v", page.Events)
	}

	// A no-op save must not add history.
	if _, _, err := setStatus(svc, ctx, admin, p.ID, service.StatusPlanned, "Soon"); err != nil {
		t.Fatal(err)
	}
	if page, err = svc.PostEvents(ctx, admin, p.ID); err != nil || len(page.Events) != 3 {
		t.Fatalf("no-op added events: %+v err=%v", page, err)
	}

	// A status move and a publish in one save are two decisions.
	yes := true
	if _, _, err := svc.UpdateStatus(ctx, admin, p.ID, service.StatusUpdate{
		Status: service.StatusDone, Response: "Soon", PublishChangelog: &yes,
	}); err != nil {
		t.Fatal(err)
	}
	page, err = svc.PostEvents(ctx, admin, p.ID)
	if err != nil || len(page.Events) != 5 || page.Events[3].ToStatus != "done" || page.Events[4].ToStatus != "published" {
		t.Fatalf("publish events: %+v err=%v", page.Events, err)
	}

	if _, err := svc.SetChangelogPublished(ctx, admin, p.ID, false); err != nil {
		t.Fatal(err)
	}
	if page, err = svc.PostEvents(ctx, admin, p.ID); err != nil || len(page.Events) != 6 || page.Events[5].Kind != "changelog" || page.Events[5].ToStatus != "unpublished" {
		t.Fatalf("unpublish events: %+v", page.Events)
	}

	// Republishing and unpublishing are real decisions; a second unpublish
	// in a row is a no-op.
	if _, err := svc.SetChangelogPublished(ctx, admin, p.ID, true); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.SetChangelogPublished(ctx, admin, p.ID, false); err != nil {
		t.Fatal(err)
	}
	if page, err = svc.PostEvents(ctx, admin, p.ID); err != nil || len(page.Events) != 8 {
		t.Fatalf("republish events: %+v err=%v", page, err)
	}
	before := len(page.Events)
	if _, err := svc.SetChangelogPublished(ctx, admin, p.ID, false); err != nil {
		t.Fatal(err)
	}
	if page, err = svc.PostEvents(ctx, admin, p.ID); err != nil || len(page.Events) != before {
		t.Fatalf("second unpublish should be a no-op: %+v err=%v", page, err)
	}

	// Merging a duplicate records the decision on the source.
	dupe, err := svc.CreatePost(ctx, author, service.CreatePostInput{Title: "Duplicate idea"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.MergePost(ctx, admin, dupe.ID, p.ID); err != nil {
		t.Fatal(err)
	}
	dupePage, err := svc.PostEvents(ctx, admin, dupe.ID)
	if err != nil || len(dupePage.Events) != 2 || dupePage.Events[1].Kind != "merge" {
		t.Fatalf("merge events: %+v err=%v", dupePage, err)
	}
}

func TestDecisionTimelineResponseClearAndStatusMove(t *testing.T) {
	svc, fm := newTestService(t)
	ctx := context.Background()
	author := signIn(t, svc, fm, "lan@example.com")
	admin := signIn(t, svc, fm, "boss@acme.com")

	p, err := svc.CreatePost(ctx, author, service.CreatePostInput{Title: "Clear the response"})
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := setStatus(svc, ctx, admin, p.ID, service.StatusOpen, "Looking into it."); err != nil {
		t.Fatal(err)
	}
	if _, _, err := setStatus(svc, ctx, admin, p.ID, service.StatusOpen, ""); err != nil {
		t.Fatal(err)
	}
	page, err := svc.PostEvents(ctx, admin, p.ID)
	if err != nil || len(page.Events) != 3 || page.Events[2].Kind != "response_cleared" {
		t.Fatalf("cleared response events: %+v err=%v", page, err)
	}

	// Moving a published idea out of Done unpublishes it and records both.
	yes := true
	if _, _, err := svc.UpdateStatus(ctx, admin, p.ID, service.StatusUpdate{
		Status: service.StatusDone, Response: "Shipped.", PublishChangelog: &yes,
	}); err != nil {
		t.Fatal(err)
	}
	if _, _, err := setStatus(svc, ctx, admin, p.ID, service.StatusPlanned, "Shipped."); err != nil {
		t.Fatal(err)
	}
	page, err = svc.PostEvents(ctx, admin, p.ID)
	if err != nil {
		t.Fatal(err)
	}
	n := len(page.Events)
	if n < 2 || page.Events[n-2].Kind != "status" || page.Events[n-2].ToStatus != "planned" || page.Events[n-1].Kind != "changelog" || page.Events[n-1].ToStatus != "unpublished" {
		t.Fatalf("reopen events: %+v", page.Events)
	}
}

func TestDecisionTimelineRequiresAdmin(t *testing.T) {
	svc, fm := newTestService(t)
	ctx := context.Background()
	author := signIn(t, svc, fm, "lan@example.com")
	p, err := svc.CreatePost(ctx, author, service.CreatePostInput{Title: "Private timeline"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.PostEvents(ctx, author, p.ID); !errors.Is(err, service.ErrForbidden) {
		t.Fatalf("member read timeline: %v", err)
	}
	if _, err := svc.PostEvents(ctx, &service.User{ID: 999, IsAdmin: true}, 999999); !errors.Is(err, service.ErrPostNotFound) {
		t.Fatalf("missing post returned %v, want post_not_found", err)
	}
}

func TestDecisionTimelinePageAndCascade(t *testing.T) {
	fm := &fakeMail{}
	svc, st := newTestServiceWithStore(t, fm)
	ctx := context.Background()
	author := signIn(t, svc, fm, "lan@example.com")
	admin := signIn(t, svc, fm, "boss@acme.com")
	p, err := svc.CreatePost(ctx, author, service.CreatePostInput{Title: "Long history"})
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 104; i++ {
		if err := st.InsertPostEvent(ctx, p.ID, admin.ID, "status", "open", "open", "planned", "planned", int64(1000+i)); err != nil {
			t.Fatal(err)
		}
	}
	page, err := svc.PostEvents(ctx, admin, p.ID)
	if err != nil || len(page.Events) != 100 || !page.HasMore {
		t.Fatalf("paged events: len=%d hasMore=%v err=%v", len(page.Events), page.HasMore, err)
	}
	if page.Events[0].Kind == "created" {
		t.Fatalf("oldest event should be truncated: %+v", page.Events[0])
	}

	// Deleting the actor keeps the event; deleting the post removes it.
	if _, err := st.DB.ExecContext(ctx, `DELETE FROM users WHERE id = ?`, admin.ID); err != nil {
		t.Fatal(err)
	}
	page, err = svc.PostEvents(ctx, &service.User{ID: 999, IsAdmin: true}, p.ID)
	if err != nil || len(page.Events) != 100 || page.Events[99].ActorName != "" {
		t.Fatalf("actor delete: %+v err=%v", page.Events[len(page.Events)-1], err)
	}
	if _, err := st.DB.ExecContext(ctx, `DELETE FROM posts WHERE id = ?`, p.ID); err != nil {
		t.Fatal(err)
	}
	var n int
	if err := st.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM post_events WHERE post_id = ?`, p.ID).Scan(&n); err != nil || n != 0 {
		t.Fatalf("events left after post delete: %d err=%v", n, err)
	}
}

func TestInsightsDecisionSpeed(t *testing.T) {
	svc, fm := newTestService(t)
	ctx := context.Background()
	author := signIn(t, svc, fm, "lan@example.com")
	admin := signIn(t, svc, fm, "boss@acme.com")
	p, err := svc.CreatePost(ctx, author, service.CreatePostInput{Title: "Measure me"})
	if err != nil {
		t.Fatal(err)
	}

	start := time.Now()
	svc.Now = func() time.Time { return start.Add(2 * time.Hour) }
	if _, _, err := setStatus(svc, ctx, admin, p.ID, service.StatusPlanned, "On it."); err != nil {
		t.Fatal(err)
	}
	svc.Now = func() time.Time { return start.Add(48 * time.Hour) }
	if _, _, err := setStatus(svc, ctx, admin, p.ID, service.StatusDone, "On it."); err != nil {
		t.Fatal(err)
	}

	in, err := svc.Insights(ctx, admin)
	if err != nil {
		t.Fatal(err)
	}
	if in.ResponseSamples != 1 || in.ShipSamples != 1 {
		t.Fatalf("samples = response %d, ship %d", in.ResponseSamples, in.ShipSamples)
	}
	if in.ResponseMedianHours < 1.9 || in.ResponseMedianHours > 2.1 {
		t.Fatalf("response median = %.2f hours, want ~2", in.ResponseMedianHours)
	}
	if in.ShipMedianDays < 1.9 || in.ShipMedianDays > 2.1 {
		t.Fatalf("ship median = %.2f days, want ~2", in.ShipMedianDays)
	}

	// A post without a response or Done move is not counted, but the second
	// post proves the cache was actually recomputed.
	if _, err := svc.CreatePost(ctx, author, service.CreatePostInput{Title: "Unmeasured"}); err != nil {
		t.Fatal(err)
	}
	in, err = svc.Insights(ctx, admin)
	if err != nil {
		t.Fatal(err)
	}
	if in.Current.Ideas != 2 || in.ResponseSamples != 1 || in.ShipSamples != 1 {
		t.Fatalf("unmeasured post changed samples: %+v", in)
	}
}

func TestInsightsCustomDoneStatusSurvivesDeletion(t *testing.T) {
	svc, fm := newTestService(t)
	ctx := context.Background()
	author := signIn(t, svc, fm, "lan@example.com")
	admin := signIn(t, svc, fm, "boss@acme.com")
	shipped, err := svc.CreateStatus(ctx, admin, "Shipped", service.KindDone)
	if err != nil {
		t.Fatal(err)
	}
	archive, err := svc.CreateStatus(ctx, admin, "Archive", service.KindDone)
	if err != nil {
		t.Fatal(err)
	}
	p, err := svc.CreatePost(ctx, author, service.CreatePostInput{Title: "Custom done"})
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := setStatus(svc, ctx, admin, p.ID, service.Status(shipped.Slug), "Live."); err != nil {
		t.Fatal(err)
	}
	if in, err := svc.Insights(ctx, admin); err != nil || in.ShipSamples != 1 {
		t.Fatalf("custom done samples: %+v err=%v", in, err)
	}

	// Deleting the status moves the idea but must not erase the ship sample.
	if err := svc.DeleteStatus(ctx, admin, shipped.Slug, archive.Slug); err != nil {
		t.Fatal(err)
	}
	in, err := svc.Insights(ctx, admin)
	if err != nil || in.ShipSamples != 1 {
		t.Fatalf("ship sample after status delete: %+v err=%v", in, err)
	}
	page, err := svc.PostEvents(ctx, admin, p.ID)
	if err != nil {
		t.Fatal(err)
	}
	var moved bool
	for _, e := range page.Events {
		if e.Kind == "status_moved" && e.FromStatus == shipped.Slug && e.ToStatus == archive.Slug {
			moved = true
		}
	}
	if !moved {
		t.Fatalf("status move event missing: %+v", page.Events)
	}
}

func TestInsightsEmpty(t *testing.T) {
	svc, fm := newTestService(t)
	ctx := context.Background()
	admin := signIn(t, svc, fm, "boss@acme.com")
	in, err := svc.Insights(ctx, admin)
	if err != nil {
		t.Fatal(err)
	}
	if in.ResponseSamples != 0 || in.ShipSamples != 0 || in.ResponseMedianHours != 0 || in.ShipMedianDays != 0 {
		t.Fatalf("empty insights: %+v", in)
	}
}
