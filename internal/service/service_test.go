package service_test

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"

	"wada-feedback/internal/mail"
	"wada-feedback/internal/service"
	"wada-feedback/internal/store"
)

type fakeMail struct{ sent []mail.Message }

func (f *fakeMail) Send(_ context.Context, m mail.Message) error {
	f.sent = append(f.sent, m)
	return nil
}

var linkRe = regexp.MustCompile(`https?://\S+/api/auth/verify\?(\S+)`)

func (f *fakeMail) lastToken(t *testing.T) string {
	t.Helper()
	if len(f.sent) == 0 {
		t.Fatal("expected an email to be sent")
	}
	m := linkRe.FindStringSubmatch(f.sent[len(f.sent)-1].Body)
	if len(m) < 2 {
		t.Fatalf("no verify link in body: %s", f.sent[len(f.sent)-1].Body)
	}
	q, err := url.ParseQuery(m[1])
	if err != nil {
		t.Fatal(err)
	}
	return q.Get("token")
}

func newTestService(t *testing.T) (*service.Service, *fakeMail) {
	t.Helper()
	st, err := store.Open(context.Background(), ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	fm := &fakeMail{}
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	svc := service.New(st, fm, service.Options{
		BaseURL:       "http://localhost:8080",
		SiteName:      "Acme Feedback",
		AdminEmail:    "boss@acme.com",
		SessionSecret: "test-secret-0123456789abcdef0123456789abcdef",
	}, log)
	return svc, fm
}

func signIn(t *testing.T, svc *service.Service, fm *fakeMail, email string) *service.User {
	t.Helper()
	ctx := context.Background()
	if err := svc.RequestLink(ctx, email, "/", "en"); err != nil {
		t.Fatal(err)
	}
	_, u, _, err := svc.VerifyLink(ctx, fm.lastToken(t))
	if err != nil {
		t.Fatal(err)
	}
	return u
}

func assertCode(t *testing.T, err error, code string) {
	t.Helper()
	var se *service.Error
	if !errors.As(err, &se) || se.Code != code {
		t.Fatalf("got err %v, want service error %q", err, code)
	}
}

func TestMagicLinkAndRoles(t *testing.T) {
	svc, fm := newTestService(t)
	ctx := context.Background()

	// Admin email automatically gets the admin role.
	admin := signIn(t, svc, fm, "BOSS@acme.com")
	if !admin.IsAdmin {
		t.Fatal("ADMIN_EMAIL user should be admin")
	}

	// Regular user is a member; link works only once.
	if err := svc.RequestLink(ctx, "lan@example.com", "/new", "en"); err != nil {
		t.Fatal(err)
	}
	tok := fm.lastToken(t)
	sess, u, isNew, err := svc.VerifyLink(ctx, tok)
	if err != nil || !isNew || u.IsAdmin {
		t.Fatalf("verify: isNew=%v admin=%v err=%v", isNew, u.IsAdmin, err)
	}
	// Replaying the same token fails.
	_, _, _, err = svc.VerifyLink(ctx, tok)
	assertCode(t, err, "invalid_link")

	// Session resolves and can be logged out.
	got, _, err := svc.SessionUser(ctx, sess)
	if err != nil || got == nil || got.ID != u.ID {
		t.Fatalf("session user: %+v err=%v", got, err)
	}
	if err := svc.Logout(ctx, sess); err != nil {
		t.Fatal(err)
	}
	if got, _, _ := svc.SessionUser(ctx, sess); got != nil {
		t.Fatal("session should be gone after logout")
	}

	// Expired link is rejected.
	if err := svc.RequestLink(ctx, "lan@example.com", "/", "en"); err != nil {
		t.Fatal(err)
	}
	tok = fm.lastToken(t)
	svc.Now = func() time.Time { return time.Now().Add(20 * time.Minute) }
	_, _, _, err = svc.VerifyLink(ctx, tok)
	assertCode(t, err, "invalid_link")
}

func TestPostLifecycleAndRules(t *testing.T) {
	svc, fm := newTestService(t)
	ctx := context.Background()
	lan := signIn(t, svc, fm, "lan@example.com")
	minh := signIn(t, svc, fm, "minh@example.com")
	admin := signIn(t, svc, fm, "boss@acme.com")

	// Validation: too-short title rejected.
	_, err := svc.CreatePost(ctx, lan, "hi", "")
	assertCode(t, err, "invalid_title")

	// Creating a post auto-votes for the author (votes = 1, voted = true).
	p, err := svc.CreatePost(ctx, lan, "Dark mode for the mobile app", "Bright screens hurt at night.")
	if err != nil {
		t.Fatal(err)
	}
	if p.Votes != 1 || !p.Voted || p.Status != service.StatusOpen {
		t.Fatalf("created post: %+v", p)
	}

	// Similar posts FTS finds it while someone types a related title.
	sim, err := svc.SimilarPosts(ctx, minh, "Mobile dark theme")
	if err != nil || len(sim) != 1 || sim[0].ID != p.ID {
		t.Fatalf("similar: %+v err=%v", sim, err)
	}

	// Minh votes → 2, votes again → 1.
	res, err := svc.ToggleVote(ctx, minh, p.ID)
	if err != nil || !res.Voted || res.Votes != 2 {
		t.Fatalf("vote on: %+v err=%v", res, err)
	}
	res, err = svc.ToggleVote(ctx, minh, p.ID)
	if err != nil || res.Voted || res.Votes != 1 {
		t.Fatalf("vote off: %+v err=%v", res, err)
	}
	_, _ = svc.ToggleVote(ctx, minh, p.ID) // vote back on so Minh is a subscriber

	// Only the author can edit while open.
	_, err = svc.UpdatePost(ctx, minh, p.ID, "Hijacked title", "")
	assertCode(t, err, "post_not_editable")
	p, err = svc.UpdatePost(ctx, lan, p.ID, "Dark mode for iOS and Android", "Updated details.")
	if err != nil || p.Title != "Dark mode for iOS and Android" {
		t.Fatalf("update: %+v err=%v", p, err)
	}

	// Non-admin cannot change status.
	_, err = svc.SetStatus(ctx, lan, p.ID, service.StatusPlanned, "sure")
	assertCode(t, err, "forbidden")

	// Admin moves to planned → author and voter both get an email; author can no longer edit/delete.
	before := len(fm.sent)
	p, err = svc.SetStatus(ctx, admin, p.ID, service.StatusPlanned, "Starting in Q1!")
	if err != nil || p.Status != service.StatusPlanned || p.Response != "Starting in Q1!" {
		t.Fatalf("set status: %+v err=%v", p, err)
	}
	if got := len(fm.sent) - before; got != 2 {
		t.Fatalf("status change sent %d emails, want 2 (author + voter)", got)
	}
	_, err = svc.UpdatePost(ctx, lan, p.ID, "Try edit after planned", "")
	assertCode(t, err, "post_not_editable")
	err = svc.DeletePost(ctx, lan, p.ID)
	assertCode(t, err, "post_not_editable")

	// Closing the post (done/declined) locks voting and member comments.
	if _, err := svc.SetStatus(ctx, admin, p.ID, service.StatusDone, "Shipped!"); err != nil {
		t.Fatal(err)
	}
	_, err = svc.ToggleVote(ctx, minh, p.ID)
	assertCode(t, err, "post_closed")
	_, err = svc.CreateComment(ctx, minh, p.ID, "Too late?")
	assertCode(t, err, "post_closed")
	// Admin can still comment on a closed post, and reopen it.
	if _, err := svc.CreateComment(ctx, admin, p.ID, "Release notes link."); err != nil {
		t.Fatalf("admin comment on closed post: %v", err)
	}

	// Roadmap has the post in the Done column.
	rm, err := svc.Roadmap(ctx, nil)
	if err != nil || len(rm.Done) != 1 || rm.Done[0].ID != p.ID {
		t.Fatalf("roadmap: %+v err=%v", rm, err)
	}
}

// The language a sign-in link was requested in flows to the new account and its emails.
func TestLanguageFollowsTheAccount(t *testing.T) {
	svc, fm := newTestService(t)
	ctx := context.Background()

	if err := svc.RequestLink(ctx, "lan@example.com", "/", "vi"); err != nil {
		t.Fatal(err)
	}
	signInMail := fm.sent[len(fm.sent)-1]
	if !strings.Contains(signInMail.Subject, "Liên kết đăng nhập") || !strings.Contains(signInMail.Body, "Xin chào") {
		t.Fatalf("sign-in email not in Vietnamese: %+v", signInMail)
	}
	_, lan, _, err := svc.VerifyLink(ctx, fm.lastToken(t))
	if err != nil {
		t.Fatal(err)
	}
	if lan.Lang != "vi" {
		t.Fatalf("new account lang = %q, want vi", lan.Lang)
	}

	admin := signIn(t, svc, fm, "boss@acme.com")
	if admin.Lang != "en" {
		t.Fatalf("admin lang = %q, want en", admin.Lang)
	}
	p, err := svc.CreatePost(ctx, lan, "Export reports to CSV", "")
	if err != nil {
		t.Fatal(err)
	}
	before := len(fm.sent)
	if _, err := svc.SetStatus(ctx, admin, p.ID, service.StatusPlanned, ""); err != nil {
		t.Fatal(err)
	}
	if got := len(fm.sent) - before; got != 1 {
		t.Fatalf("status change sent %d emails, want 1", got)
	}
	statusMail := fm.sent[len(fm.sent)-1]
	if !strings.Contains(statusMail.Subject, "Cập nhật") || !strings.Contains(statusMail.Body, "Đã lên kế hoạch") {
		t.Fatalf("status email not in Vietnamese: %+v", statusMail)
	}

	// The account language can be changed, and unknown values are rejected.
	if got, err := svc.SetLang(ctx, lan, "en"); err != nil || got.Lang != "en" {
		t.Fatalf("SetLang(en): %+v err=%v", got, err)
	}
	_, err = svc.SetLang(ctx, lan, "fr")
	assertCode(t, err, "invalid_lang")
}

func TestNotificationOptOut(t *testing.T) {
	svc, fm := newTestService(t)
	ctx := context.Background()
	lan := signIn(t, svc, fm, "lan@example.com")
	minh := signIn(t, svc, fm, "minh@example.com")
	admin := signIn(t, svc, fm, "boss@acme.com")
	if !lan.Notify || !minh.Notify {
		t.Fatal("new accounts should start subscribed to status emails")
	}

	p, err := svc.CreatePost(ctx, lan, "Export the roadmap as CSV", "")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.ToggleVote(ctx, minh, p.ID); err != nil {
		t.Fatal(err)
	}

	// Author + voter both get the status email, and it carries an unsubscribe link.
	before := len(fm.sent)
	if _, err := svc.SetStatus(ctx, admin, p.ID, service.StatusPlanned, ""); err != nil {
		t.Fatal(err)
	}
	if got := len(fm.sent) - before; got != 2 {
		t.Fatalf("status change sent %d emails, want 2", got)
	}
	link := regexp.MustCompile(`/api/unsubscribe\?u=(\d+)&token=([0-9a-f]+)`)
	m := link.FindStringSubmatch(fm.sent[len(fm.sent)-1].Body)
	if m == nil {
		t.Fatalf("no unsubscribe link in body: %s", fm.sent[len(fm.sent)-1].Body)
	}
	id, _ := strconv.ParseInt(m[1], 10, 64)

	// A forged token is rejected and changes nothing.
	if err := svc.Unsubscribe(ctx, id, "deadbeef"); !errors.Is(err, service.ErrInvalidUnsub) {
		t.Fatalf("forged token: %v", err)
	}
	// A token for one user cannot silence another.
	if err := svc.Unsubscribe(ctx, minh.ID, svc.UnsubscribeToken(lan.ID)); !errors.Is(err, service.ErrInvalidUnsub) {
		t.Fatalf("token borrowed from another user: %v", err)
	}

	// The real link works, and only that user stops receiving mail.
	if err := svc.Unsubscribe(ctx, id, m[2]); err != nil {
		t.Fatal(err)
	}
	before = len(fm.sent)
	if _, err := svc.SetStatus(ctx, admin, p.ID, service.StatusInProgress, ""); err != nil {
		t.Fatal(err)
	}
	if got := len(fm.sent) - before; got != 1 {
		t.Fatalf("after unsubscribe sent %d emails, want 1", got)
	}

	// The signed-in toggle turns it back on.
	for _, u := range []*service.User{lan, minh} {
		got, err := svc.SetNotify(ctx, u, true)
		if err != nil || !got.Notify {
			t.Fatalf("SetNotify(true): %+v err=%v", got, err)
		}
	}
	before = len(fm.sent)
	if _, err := svc.SetStatus(ctx, admin, p.ID, service.StatusDone, ""); err != nil {
		t.Fatal(err)
	}
	if got := len(fm.sent) - before; got != 2 {
		t.Fatalf("after resubscribe sent %d emails, want 2", got)
	}
}

// The settings page reads the flag from the session lookup, not from the sign-in result.
func TestNotifyFlagComesFromSession(t *testing.T) {
	svc, fm := newTestService(t)
	ctx := context.Background()
	signIn(t, svc, fm, "lan@example.com")
	if err := svc.RequestLink(ctx, "lan@example.com", "/", "en"); err != nil {
		t.Fatal(err)
	}
	sess, _, _, err := svc.VerifyLink(ctx, fm.lastToken(t))
	if err != nil {
		t.Fatal(err)
	}
	if u, _, err := svc.SessionUser(ctx, sess); err != nil || u == nil || !u.Notify {
		t.Fatalf("session user: %+v err=%v", u, err)
	}
	if err := svc.Unsubscribe(ctx, 1, svc.UnsubscribeToken(1)); err != nil {
		t.Fatal(err)
	}
	if u, _, err := svc.SessionUser(ctx, sess); err != nil || u == nil || u.Notify {
		t.Fatalf("after unsubscribe: %+v err=%v", u, err)
	}
}

func TestUserActivity(t *testing.T) {
	svc, fm := newTestService(t)
	ctx := context.Background()
	lan := signIn(t, svc, fm, "lan@example.com")
	minh := signIn(t, svc, fm, "minh@example.com")

	p1, err := svc.CreatePost(ctx, lan, "Keyboard shortcuts on board", "")
	if err != nil {
		t.Fatal(err)
	}
	p2, err := svc.CreatePost(ctx, minh, "Slack webhook notifications", "")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.ToggleVote(ctx, lan, p2.ID); err != nil {
		t.Fatal(err)
	}

	act, err := svc.UserActivity(ctx, lan)
	if err != nil {
		t.Fatal(err)
	}
	if len(act.Submitted) != 1 || act.Submitted[0].ID != p1.ID {
		t.Fatalf("submitted: %+v, want [%d]", act.Submitted, p1.ID)
	}
	if len(act.Voted) != 2 || act.Voted[0].ID != p2.ID || act.Voted[1].ID != p1.ID {
		t.Fatalf("voted: %+v, want [%d, %d]", act.Voted, p2.ID, p1.ID)
	}
}

func TestTopPagingIgnoresVoteChanges(t *testing.T) {
	svc, fm := newTestService(t)
	ctx := context.Background()
	lan := signIn(t, svc, fm, "lan@example.com")
	minh := signIn(t, svc, fm, "minh@example.com")
	kim := signIn(t, svc, fm, "kim@example.com")

	// 25 posts tied at 1 vote, so the tiebreaker alone orders them. Three authors
	// keep each one under the 10-per-hour posting limit.
	authors := []*service.User{lan, minh, kim}
	for i := range 25 {
		if _, err := svc.CreatePost(ctx, authors[i%3], fmt.Sprintf("Idea number %02d", i), ""); err != nil {
			t.Fatal(err)
		}
	}

	first, err := svc.ListPosts(ctx, minh, service.ListInput{})
	if err != nil || len(first.Posts) != 20 || first.NextCursor == "" {
		t.Fatalf("first page: %d posts cursor=%q err=%v", len(first.Posts), first.NextCursor, err)
	}
	if _, err := svc.ToggleVote(ctx, minh, first.Posts[10].ID); err != nil {
		t.Fatal(err)
	}
	second, err := svc.ListPosts(ctx, minh, service.ListInput{Cursor: first.NextCursor})
	if err != nil || len(second.Posts) != 5 {
		t.Fatalf("second page: %d posts err=%v", len(second.Posts), err)
	}

	seen := map[int64]bool{}
	for _, p := range append(first.Posts, second.Posts...) {
		if seen[p.ID] {
			t.Fatalf("post %d listed twice across pages", p.ID)
		}
		seen[p.ID] = true
	}
	if len(seen) != 25 {
		t.Fatalf("paged %d of 25 posts", len(seen))
	}

	_, err = svc.ListPosts(ctx, minh, service.ListInput{Cursor: "garbage"})
	assertCode(t, err, "invalid_cursor")
}
