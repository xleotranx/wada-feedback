package service_test

import (
	"context"
	"math"
	"testing"

	"wada-feedback/internal/service"
)

// SQLite promotes an overflowing vote_count increment to REAL, which then fails
// the int64 scan. Saturate so a legacy/imported total at the ceiling cannot turn
// a vote into a 500.
func TestToggleVoteSaturatesVoteTotalAtCeiling(t *testing.T) {
	mail := &fakeMail{}
	svc, st := newTestServiceWithStore(t, mail)
	ctx := context.Background()
	admin := signIn(t, svc, mail, "boss@acme.com")
	voter := signIn(t, svc, mail, "lan@example.com")

	post, err := svc.CreatePost(ctx, admin, service.CreatePostInput{Title: "Maximum votes idea"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.DB.ExecContext(ctx, `UPDATE posts SET vote_count = ? WHERE id = ?`, int64(math.MaxInt64), post.ID); err != nil {
		t.Fatal(err)
	}
	res, err := svc.ToggleVote(ctx, voter, post.ID)
	if err != nil {
		t.Fatal(err)
	}
	if !res.Voted || res.Votes != math.MaxInt64 {
		t.Fatalf("vote result = %+v, want voted at %d", res, int64(math.MaxInt64))
	}
}

// A merged source keeps its vote rows for its own counter, but after unvoting
// the target those rows must not make the target look voted again in activity.
func TestUnvoteAfterMergeClearsSourceVote(t *testing.T) {
	mail := &fakeMail{}
	svc, st := newTestServiceWithStore(t, mail)
	ctx := context.Background()
	admin := signIn(t, svc, mail, "boss@acme.com")
	lan := signIn(t, svc, mail, "lan@example.com")
	minh := signIn(t, svc, mail, "minh@example.com")
	kim := signIn(t, svc, mail, "kim@example.com")

	target, err := svc.CreatePost(ctx, lan, service.CreatePostInput{Title: "Canonical target idea"})
	if err != nil {
		t.Fatal(err)
	}
	source, err := svc.CreatePost(ctx, minh, service.CreatePostInput{Title: "Merged duplicate idea"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.ToggleVote(ctx, kim, source.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.MergePost(ctx, admin, source.ID, target.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.ToggleVote(ctx, kim, target.ID); err != nil {
		t.Fatal(err)
	}
	act, err := svc.UserActivity(ctx, kim)
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range act.Voted {
		if p.ID == target.ID {
			t.Fatalf("activity still lists target %d after unvote: %+v", target.ID, act.Voted)
		}
	}
	got, err := svc.GetPost(ctx, kim, target.ID)
	if err != nil || got.Voted {
		t.Fatalf("target after unvote: voted=%v err=%v", got != nil && got.Voted, err)
	}
	assertCounters(t, st)
}
