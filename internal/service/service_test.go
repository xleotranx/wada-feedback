package service_test

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"io"
	"log/slog"
	"net/url"
	"os"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"wada-feedback/internal/mail"
	"wada-feedback/internal/service"
	"wada-feedback/internal/store"
	"wada-feedback/internal/webhook"
)

type fakeMail struct {
	mu   sync.Mutex
	sent []mail.Message
}

func (f *fakeMail) Send(_ context.Context, m mail.Message) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.sent = append(f.sent, m)
	return nil
}

type fakeWebhook struct {
	events []webhook.Event
	secret string
	url    string
}

func (f *fakeWebhook) Send(_ context.Context, targetURL, secret string, ev webhook.Event) error {
	f.url = targetURL
	f.secret = secret
	f.events = append(f.events, ev)
	return nil
}

var linkRe = regexp.MustCompile(`https?://\S+/api/auth/verify\?(\S+)`)

func (f *fakeMail) lastToken(t *testing.T) string {
	t.Helper()
	f.mu.Lock()
	defer f.mu.Unlock()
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

func newTestServiceWithWebhook(t *testing.T) (*service.Service, *fakeMail, *fakeWebhook) {
	t.Helper()
	st, err := store.Open(context.Background(), ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	fm := &fakeMail{}
	fw := &fakeWebhook{}
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	svc := service.New(st, fm, service.Options{
		BaseURL:       "http://localhost:8080",
		SiteName:      "Acme Feedback",
		AdminEmail:    "boss@acme.com",
		SessionSecret: "test-secret-0123456789abcdef0123456789abcdef",
		UploadsDir:    t.TempDir(),
		Webhook:       fw,
		WebhookURL:    "https://hooks.example.test/feedback",
		WebhookSecret: "wh-secret",
	}, log)
	return svc, fm, fw
}

func newTestService(t *testing.T) (*service.Service, *fakeMail) {
	svc, fm, _ := newTestServiceWithWebhook(t)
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
	_, err := svc.CreatePost(ctx, lan, service.CreatePostInput{Title: "hi"})
	assertCode(t, err, "invalid_title")

	// Creating a post auto-votes for the author (votes = 1, voted = true).
	p, err := svc.CreatePost(ctx, lan, service.CreatePostInput{
		Title: "Dark mode for the mobile app",
		Body:  "Bright screens hurt at night.",
	})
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
	_, err = svc.UpdatePost(ctx, minh, p.ID, service.UpdatePostInput{Title: "Hijacked title"})
	assertCode(t, err, "post_not_editable")
	p, err = svc.UpdatePost(ctx, lan, p.ID, service.UpdatePostInput{
		Title: "Dark mode for iOS and Android",
		Body:  "Updated details.",
	})
	if err != nil || p.Title != "Dark mode for iOS and Android" {
		t.Fatalf("update: %+v err=%v", p, err)
	}

	// Non-admin cannot change status.
	_, _, err = svc.SetStatus(ctx, lan, p.ID, service.StatusPlanned, "sure")
	assertCode(t, err, "forbidden")

	// Admin moves to planned → author and voter both get an email; author can no longer edit/delete.
	before := len(fm.sent)
	p, _, err = svc.SetStatus(ctx, admin, p.ID, service.StatusPlanned, "Starting in Q1!")
	if err != nil || p.Status != service.StatusPlanned || p.Response != "Starting in Q1!" {
		t.Fatalf("set status: %+v err=%v", p, err)
	}
	if got := len(fm.sent) - before; got != 2 {
		t.Fatalf("status change sent %d emails, want 2 (author + voter)", got)
	}
	_, err = svc.UpdatePost(ctx, lan, p.ID, service.UpdatePostInput{Title: "Try edit after planned"})
	assertCode(t, err, "post_not_editable")
	err = svc.DeletePost(ctx, lan, p.ID)
	assertCode(t, err, "post_not_editable")

	// Closing the post (done/declined) locks voting and member comments.
	if _, _, err := svc.SetStatus(ctx, admin, p.ID, service.StatusDone, "Shipped!"); err != nil {
		t.Fatal(err)
	}
	_, err = svc.ToggleVote(ctx, minh, p.ID)
	assertCode(t, err, "post_closed")
	_, err = svc.CreateComment(ctx, minh, p.ID, "Too late?", nil)
	assertCode(t, err, "post_closed")
	// Admin can still comment on a closed post, and reopen it.
	if _, err := svc.CreateComment(ctx, admin, p.ID, "Release notes link.", nil); err != nil {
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
	p, err := svc.CreatePost(ctx, lan, service.CreatePostInput{Title: "Export reports to CSV"})
	if err != nil {
		t.Fatal(err)
	}
	before := len(fm.sent)
	if _, _, err := svc.SetStatus(ctx, admin, p.ID, service.StatusPlanned, ""); err != nil {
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

	p, err := svc.CreatePost(ctx, lan, service.CreatePostInput{Title: "Export the roadmap as CSV"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.ToggleVote(ctx, minh, p.ID); err != nil {
		t.Fatal(err)
	}

	// Author + voter both get the status email, and it carries an unsubscribe link.
	before := len(fm.sent)
	if _, _, err := svc.SetStatus(ctx, admin, p.ID, service.StatusPlanned, ""); err != nil {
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
	if _, _, err := svc.SetStatus(ctx, admin, p.ID, service.StatusInProgress, ""); err != nil {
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
	if _, _, err := svc.SetStatus(ctx, admin, p.ID, service.StatusDone, ""); err != nil {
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

	p1, err := svc.CreatePost(ctx, lan, service.CreatePostInput{Title: "Keyboard shortcuts on board"})
	if err != nil {
		t.Fatal(err)
	}
	p2, err := svc.CreatePost(ctx, minh, service.CreatePostInput{Title: "Slack webhook notifications"})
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
		if _, err := svc.CreatePost(ctx, authors[i%3], service.CreatePostInput{Title: fmt.Sprintf("Idea number %02d", i)}); err != nil {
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

func makeTestPNG(t *testing.T, w, h int) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			img.Set(x, y, color.RGBA{R: 80, G: 120, B: 220, A: 255})
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestAttachmentsLifecycle(t *testing.T) {
	svc, fm := newTestService(t)
	ctx := context.Background()
	lan := signIn(t, svc, fm, "lan@example.com")
	minh := signIn(t, svc, fm, "minh@example.com")

	// Reject non-image payload.
	_, err := svc.UploadAttachment(ctx, lan, "notes.txt", []byte("not an image"))
	assertCode(t, err, "invalid_image")

	// Large image is resized to max 1600px.
	big := makeTestPNG(t, 2000, 1000)
	att1, err := svc.UploadAttachment(ctx, lan, "screenshot.png", big)
	if err != nil {
		t.Fatal(err)
	}
	if att1.Width != 1600 || att1.Height != 800 || att1.Mime != "image/png" {
		t.Fatalf("resized attachment: %+v", att1)
	}

	// Unattached image is hidden from other users, visible to uploader.
	if _, _, err := svc.OpenAttachment(ctx, minh, att1.ID); !errors.Is(err, service.ErrAttachmentNotFound) {
		t.Fatalf("other user open unattached: %v", err)
	}
	if _, diskPath, err := svc.OpenAttachment(ctx, lan, att1.ID); err != nil {
		t.Fatalf("uploader open unattached: %v", err)
	} else if _, err := os.Stat(diskPath); err != nil {
		t.Fatalf("attachment file missing: %v", err)
	}

	// Minh cannot attach Lan's uploaded image to Minh's post.
	_, err = svc.CreatePost(ctx, minh, service.CreatePostInput{
		Title:         "Stolen screenshot",
		AttachmentIDs: []int64{att1.ID},
	})
	assertCode(t, err, "invalid_attachment")

	// Lan attaches image to her post; now everyone can view it.
	post, err := svc.CreatePost(ctx, lan, service.CreatePostInput{
		Title:         "Broken print layout",
		Body:          "See attached screenshot.",
		AttachmentIDs: []int64{att1.ID},
	})
	if err != nil || len(post.Attachments) != 1 || post.Attachments[0].ID != att1.ID {
		t.Fatalf("post with attachment: %+v err=%v", post, err)
	}
	_, diskPath, err := svc.OpenAttachment(ctx, nil, att1.ID)
	if err != nil {
		t.Fatalf("public open attached: %v", err)
	}

	// Minh attaches an image to a comment.
	att2, err := svc.UploadAttachment(ctx, minh, "reply.png", makeTestPNG(t, 100, 100))
	if err != nil {
		t.Fatal(err)
	}
	c, err := svc.CreateComment(ctx, minh, post.ID, "Here is mine too", []int64{att2.ID})
	if err != nil || len(c.Attachments) != 1 {
		t.Fatalf("comment with attachment: %+v err=%v", c, err)
	}
	cs, err := svc.ListComments(ctx, post.ID)
	if err != nil || len(cs) != 1 || len(cs[0].Attachments) != 1 {
		t.Fatalf("list comments attachments: %+v err=%v", cs, err)
	}

	// Deleting the post cleans up attached files on disk.
	if err := svc.DeletePost(ctx, lan, post.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(diskPath); !os.IsNotExist(err) {
		t.Fatalf("expected attachment file deleted, stat err=%v", err)
	}
}

func TestTwoWayNotificationsAndWebhooks(t *testing.T) {
	svc, fm, fw := newTestServiceWithWebhook(t)
	ctx := context.Background()

	admin := signIn(t, svc, fm, "boss@acme.com")
	lan := signIn(t, svc, fm, "lan@example.com")
	minh := signIn(t, svc, fm, "minh@example.com")

	// New post alerts admin and emits post.created webhook.
	before := len(fm.sent)
	p, err := svc.CreatePost(ctx, lan, service.CreatePostInput{Title: "Add PDF receipt download"})
	if err != nil {
		t.Fatal(err)
	}
	if got := len(fm.sent) - before; got != 1 || fm.sent[len(fm.sent)-1].To != admin.Email {
		t.Fatalf("new post admin alert: got %d emails (%+v)", got, fm.sent[before:])
	}
	if len(fw.events) != 1 || fw.events[0].Type != "post.created" {
		t.Fatalf("webhook events after create: %+v", fw.events)
	}

	// Member comment notifies post author + admin (not commenter), and emits comment.created.
	before = len(fm.sent)
	if _, err := svc.CreateComment(ctx, minh, p.ID, "Me too!", nil); err != nil {
		t.Fatal(err)
	}
	if got := len(fm.sent) - before; got != 2 {
		t.Fatalf("member comment emails = %d, want 2 (author + admin)", got)
	}

	// Admin reply notifies author + prior commenter (not admin).
	before = len(fm.sent)
	if _, err := svc.CreateComment(ctx, admin, p.ID, "Working on it!", nil); err != nil {
		t.Fatal(err)
	}
	if got := len(fm.sent) - before; got != 2 {
		t.Fatalf("admin comment emails = %d, want 2 (author + commenter)", got)
	}

	// Status change emits post.status_changed webhook.
	if _, _, err := svc.SetStatus(ctx, admin, p.ID, service.StatusPlanned, "Soon!"); err != nil {
		t.Fatal(err)
	}
	if len(fw.events) != 4 || fw.events[3].Type != "post.status_changed" {
		t.Fatalf("webhook events after status change: %+v", fw.events)
	}

	// Opting out stops comment reply emails too.
	if _, err := svc.SetNotify(ctx, lan, false); err != nil {
		t.Fatal(err)
	}
	before = len(fm.sent)
	if _, err := svc.CreateComment(ctx, admin, p.ID, "Another update", nil); err != nil {
		t.Fatal(err)
	}
	if got := len(fm.sent) - before; got != 1 || fm.sent[len(fm.sent)-1].To != minh.Email {
		t.Fatalf("after opt-out emails = %+v, want only minh", fm.sent[before:])
	}
}

func TestCategoriesSettingsAndMultiAdmin(t *testing.T) {
	svc, fm, fw := newTestServiceWithWebhook(t)
	ctx := context.Background()

	// Comma-separated ADMIN_EMAIL grants admin to both.
	st, err := store.Open(ctx, ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	fm2 := &fakeMail{}
	fw2 := &fakeWebhook{}
	svc2 := service.New(st, fm2, service.Options{
		BaseURL:       "http://localhost:8080",
		SiteName:      "Acme",
		AdminEmail:    "boss@acme.com, ops@acme.com",
		SessionSecret: "test-secret-0123456789abcdef0123456789abcdef",
		UploadsDir:    t.TempDir(),
		Webhook:       fw2,
	}, slog.New(slog.NewTextHandler(io.Discard, nil)))
	a1 := signIn(t, svc2, fm2, "boss@acme.com")
	a2 := signIn(t, svc2, fm2, "ops@acme.com")
	mem := signIn(t, svc2, fm2, "user@acme.com")
	if !a1.IsAdmin || !a2.IsAdmin || mem.IsAdmin {
		t.Fatalf("roles: a1=%v a2=%v mem=%v", a1.IsAdmin, a2.IsAdmin, mem.IsAdmin)
	}

	// Promote member, then demote both back down; cannot demote the last admin.
	if u, err := svc2.SetUserRole(ctx, a1, mem.ID, true); err != nil || !u.IsAdmin {
		t.Fatalf("promote: %+v err=%v", u, err)
	}
	if _, err := svc2.SetUserRole(ctx, a1, a2.ID, false); err != nil {
		t.Fatal(err)
	}
	if _, err := svc2.SetUserRole(ctx, a1, mem.ID, false); err != nil {
		t.Fatal(err)
	}
	if _, err := svc2.SetUserRole(ctx, a1, a1.ID, false); !errors.Is(err, service.ErrLastAdmin) {
		t.Fatalf("demote last admin: %v", err)
	}

	// Categories CRUD + filtering + recategorize preserves official response.
	admin := signIn(t, svc, fm, "boss@acme.com")
	lan := signIn(t, svc, fm, "lan@example.com")
	cats, err := svc.ListCategories(ctx)
	if err != nil || len(cats) != 3 {
		t.Fatalf("default categories: %+v err=%v", cats, err)
	}
	cat, err := svc.CreateCategory(ctx, admin, "Billing & Invoices")
	if err != nil || cat.Slug != "billing-invoices" {
		t.Fatalf("create category: %+v err=%v", cat, err)
	}
	p1, err := svc.CreatePost(ctx, lan, service.CreatePostInput{
		Title:      "Invoice PDF missing tax ID",
		CategoryID: &cat.ID,
	})
	if err != nil || p1.Category == nil || p1.Category.ID != cat.ID {
		t.Fatalf("create post with category: %+v err=%v", p1, err)
	}
	if _, err := svc.CreatePost(ctx, lan, service.CreatePostInput{Title: "Uncategorized idea"}); err != nil {
		t.Fatal(err)
	}
	filtered, err := svc.ListPosts(ctx, lan, service.ListInput{Category: cat.Slug})
	if err != nil || len(filtered.Posts) != 1 || filtered.Posts[0].ID != p1.ID {
		t.Fatalf("filter by category: %+v err=%v", filtered, err)
	}
	if _, _, err := svc.SetStatus(ctx, admin, p1.ID, service.StatusPlanned, "Scheduled"); err != nil {
		t.Fatal(err)
	}
	p1, err = svc.SetPostCategory(ctx, admin, p1.ID, &cats[0].ID)
	if err != nil || p1.Category == nil || p1.Category.ID != cats[0].ID || p1.Response != "Scheduled" {
		t.Fatalf("recategorize should preserve response: %+v err=%v", p1, err)
	}

	// Workspace settings + webhook test.
	siteName := "Wada Clinic"
	heroTitle := "Patient Suggestions"
	embedOrigins := "https://clinic.example.com, https://portal.example.com/"
	updated, err := svc.UpdateAdminSettings(ctx, admin, service.UpdateSettingsInput{
		SiteName:     &siteName,
		HeroTitle:    &heroTitle,
		EmbedOrigins: &embedOrigins,
	})
	if err != nil || updated.SiteName != "Wada Clinic" || updated.EmbedOrigins != "https://clinic.example.com https://portal.example.com" {
		t.Fatalf("update settings: %+v err=%v", updated, err)
	}
	if err := svc.TestWebhook(ctx, admin); err != nil {
		t.Fatalf("test webhook: %v", err)
	}
	if fw.events[len(fw.events)-1].Type != "webhook.test" {
		t.Fatalf("expected webhook.test event, got %+v", fw.events)
	}
}

func TestMergeOnBehalfPrivateAndDomains(t *testing.T) {
	svc, fm := newTestService(t)
	ctx := context.Background()
	admin := signIn(t, svc, fm, "boss@acme.com")
	lan := signIn(t, svc, fm, "lan@example.com")
	minh := signIn(t, svc, fm, "minh@example.com")

	// Admin posts on behalf of a new customer email; customer is created & auto-voted.
	src, err := svc.CreatePost(ctx, admin, service.CreatePostInput{
		Title:           "Customer requested dark print",
		Body:            "Logged from phone call.",
		OnBehalfOfEmail: "customer@client.vn",
		OnBehalfOfName:  "Customer A",
	})
	if err != nil || src.Author.Name != "Customer A" || src.Votes != 1 {
		t.Fatalf("on behalf of: %+v err=%v", src, err)
	}
	// Non-admin cannot post on behalf of others.
	_, err = svc.CreatePost(ctx, lan, service.CreatePostInput{
		Title:           "Spoofed idea",
		OnBehalfOfEmail: "other@client.vn",
	})
	assertCode(t, err, "forbidden")

	// Target post has Lan's vote; source post has Customer A + Minh's votes.
	dst, err := svc.CreatePost(ctx, lan, service.CreatePostInput{Title: "Better print stylesheet"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.ToggleVote(ctx, minh, src.ID); err != nil {
		t.Fatal(err)
	}
	// Lan also votes on source so we verify deduplicated vote sum = 3 (lan, customer, minh).
	if _, err := svc.ToggleVote(ctx, lan, src.ID); err != nil {
		t.Fatal(err)
	}

	merged, err := svc.MergePost(ctx, admin, src.ID, dst.ID)
	if err != nil || merged.MergedInto == nil || merged.MergedInto.ID != dst.ID {
		t.Fatalf("merge: %+v err=%v", merged, err)
	}
	gotDst, err := svc.GetPost(ctx, lan, dst.ID)
	if err != nil || gotDst.Votes != 3 {
		t.Fatalf("target votes after merge = %d (err=%v), want 3", gotDst.Votes, err)
	}
	// Merged post is hidden from ListPosts and locked from voting.
	list, err := svc.ListPosts(ctx, lan, service.ListInput{})
	if err != nil {
		t.Fatal(err)
	}
	for _, item := range list.Posts {
		if item.ID == src.ID {
			t.Fatalf("merged post %d should be hidden from board list", src.ID)
		}
	}
	_, err = svc.ToggleVote(ctx, minh, src.ID)
	assertCode(t, err, "post_merged")

	// Allowed email domains restrict new sign-ins but still allow admins.
	domains := "acme.com"
	priv := true
	if _, err := svc.UpdateAdminSettings(ctx, admin, service.UpdateSettingsInput{
		AllowedDomains: &domains,
		PrivateBoard:   &priv,
	}); err != nil {
		t.Fatal(err)
	}
	err = svc.RequestLink(ctx, "outsider@gmail.com", "/", "en")
	assertCode(t, err, "domain_not_allowed")
	if err := svc.RequestLink(ctx, "staff@acme.com", "/", "en"); err != nil {
		t.Fatalf("allowed domain rejected: %v", err)
	}
	if err := svc.RequestLink(ctx, "boss@acme.com", "/", "en"); err != nil {
		t.Fatalf("admin should bypass domain allowlist: %v", err)
	}
}

// toggleMail can simulate an SMTP server that is down, so tests can assert what
// the admin is told after a status change.
type toggleMail struct {
	mu   sync.Mutex
	down bool
	sent []mail.Message
}

func (m *toggleMail) Send(_ context.Context, msg mail.Message) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.down {
		return errors.New("smtp down")
	}
	m.sent = append(m.sent, msg)
	return nil
}

func (m *toggleMail) setDown(down bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.down = down
}

func (m *toggleMail) lastToken(t *testing.T) string {
	t.Helper()
	m.mu.Lock()
	defer m.mu.Unlock()
	if len(m.sent) == 0 {
		t.Fatal("expected an email to be sent")
	}
	return verifyToken(t, m.sent[len(m.sent)-1].Body)
}

func verifyToken(t *testing.T, body string) string {
	t.Helper()
	m := linkRe.FindStringSubmatch(body)
	if len(m) < 2 {
		t.Fatalf("no verify link in body: %s", body)
	}
	q, err := url.ParseQuery(m[1])
	if err != nil {
		t.Fatal(err)
	}
	return q.Get("token")
}

func newTestServiceWithStore(t *testing.T, m mail.Mailer) (*service.Service, *store.Store) {
	t.Helper()
	st, err := store.Open(context.Background(), ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	return service.New(st, m, service.Options{
		BaseURL:       "http://localhost:8080",
		SiteName:      "Acme Feedback",
		AdminEmail:    "boss@acme.com",
		SessionSecret: "test-secret-0123456789abcdef0123456789abcdef",
		UploadsDir:    t.TempDir(),
	}, slog.New(slog.NewTextHandler(io.Discard, nil))), st
}

// A failed broadcast must be reported, not swallowed: the admin acted on the
// promise that voters would hear about the move.
func TestStatusChangeReportsEmailDelivery(t *testing.T) {
	fm := &toggleMail{}
	svc, _ := newTestServiceWithStore(t, fm)
	ctx := context.Background()

	signInWith := func(email string) *service.User {
		t.Helper()
		if err := svc.RequestLink(ctx, email, "/", "en"); err != nil {
			t.Fatal(err)
		}
		_, u, _, err := svc.VerifyLink(ctx, fm.lastToken(t))
		if err != nil {
			t.Fatal(err)
		}
		return u
	}
	admin := signInWith("boss@acme.com")
	lan := signInWith("lan@example.com")
	p, err := svc.CreatePost(ctx, lan, service.CreatePostInput{Title: "Export reports to CSV"})
	if err != nil {
		t.Fatal(err)
	}

	fm.setDown(true)
	moved, report, err := svc.SetStatus(ctx, admin, p.ID, service.StatusPlanned, "Soon!")
	if err != nil {
		t.Fatalf("set status with failing mail: %v", err)
	}
	if moved.Status != service.StatusPlanned {
		t.Fatalf("status = %q, want planned", moved.Status)
	}
	if report.Notified != 0 || report.Failed != 1 {
		t.Fatalf("report = %+v, want 0 notified / 1 failed (the author)", report)
	}

	fm.setDown(false)
	_, report, err = svc.SetStatus(ctx, admin, p.ID, service.StatusInProgress, "")
	if err != nil {
		t.Fatal(err)
	}
	if report.Notified != 1 || report.Failed != 0 {
		t.Fatalf("report = %+v, want 1 notified / 0 failed", report)
	}
}

func TestChangelogPublishesOnlyShippedIdeas(t *testing.T) {
	svc, fm := newTestService(t)
	ctx := context.Background()
	admin := signIn(t, svc, fm, "boss@acme.com")
	lan := signIn(t, svc, fm, "lan@example.com")

	p, err := svc.CreatePost(ctx, lan, service.CreatePostInput{Title: "Export reports to CSV"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.SetChangelogPublished(ctx, admin, p.ID, true); err == nil {
		t.Fatal("an open idea must not be publishable")
	} else {
		assertCode(t, err, "post_not_done")
	}
	if _, err := svc.SetChangelogPublished(ctx, lan, p.ID, true); err == nil {
		t.Fatal("a member must not publish")
	} else {
		assertCode(t, err, "forbidden")
	}

	if _, _, err := svc.SetStatus(ctx, admin, p.ID, service.StatusDone, "Shipped in v1.2."); err != nil {
		t.Fatal(err)
	}
	published, err := svc.SetChangelogPublished(ctx, admin, p.ID, true)
	if err != nil {
		t.Fatal(err)
	}
	if published.ChangelogPublishedAt == nil {
		t.Fatal("published post has no changelog timestamp")
	}
	first := *published.ChangelogPublishedAt

	// Publishing again keeps the original position in the changelog.
	svc.Now = func() time.Time { return first.Add(time.Hour) }
	again, err := svc.SetChangelogPublished(ctx, admin, p.ID, true)
	if err != nil {
		t.Fatal(err)
	}
	if again.ChangelogPublishedAt == nil || !again.ChangelogPublishedAt.Equal(first) {
		t.Fatalf("republish moved timestamp: %v -> %v", first, again.ChangelogPublishedAt)
	}

	entries, err := svc.Changelog(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 || entries[0].ID != p.ID || entries[0].Response != "Shipped in v1.2." {
		t.Fatalf("changelog = %+v", entries)
	}

	// Reopening an idea removes it from the public list and clears its timestamp.
	if _, _, err := svc.SetStatus(ctx, admin, p.ID, service.StatusPlanned, ""); err != nil {
		t.Fatal(err)
	}
	if got, err := svc.GetPost(ctx, admin, p.ID); err != nil || got.ChangelogPublishedAt != nil {
		t.Fatalf("reopened changelog timestamp = %v err=%v", got.ChangelogPublishedAt, err)
	}
	entries, err = svc.Changelog(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 0 {
		t.Fatalf("reopened idea still in changelog: %+v", entries)
	}

	// Cleanup and republishing are still guarded by status.
	if _, err := svc.SetChangelogPublished(ctx, admin, p.ID, false); err != nil {
		t.Fatalf("unpublish after reopen: %v", err)
	}
	if _, err := svc.SetChangelogPublished(ctx, admin, p.ID, true); err == nil {
		t.Fatal("a reopened idea must not be publishable")
	} else {
		assertCode(t, err, "post_not_done")
	}
}

func TestChangelogQueryRequiresDoneStatus(t *testing.T) {
	fm := &fakeMail{}
	svc, st := newTestServiceWithStore(t, fm)
	ctx := context.Background()
	admin := signIn(t, svc, fm, "boss@acme.com")
	lan := signIn(t, svc, fm, "lan@example.com")
	p, err := svc.CreatePost(ctx, lan, service.CreatePostInput{Title: "Export reports to CSV"})
	if err != nil {
		t.Fatal(err)
	}
	// Simulate a legacy/bad row: published timestamp on an open idea.
	if _, err := st.DB.ExecContext(ctx, `UPDATE posts SET changelog_published_at = unixepoch() WHERE id = ?`, p.ID); err != nil {
		t.Fatal(err)
	}
	if entries, err := svc.Changelog(ctx); err != nil || len(entries) != 0 {
		t.Fatalf("non-done changelog = %+v err=%v", entries, err)
	}
	if _, err := svc.SetChangelogPublished(ctx, admin, p.ID, true); err == nil {
		t.Fatal("publishing an open idea should fail")
	} else {
		assertCode(t, err, "post_not_done")
	}
	if _, err := svc.SetChangelogPublished(ctx, admin, p.ID, false); err != nil {
		t.Fatalf("cleaning up a stale timestamp: %v", err)
	}
}

func TestFollowAndInAppNotifications(t *testing.T) {
	svc, fm := newTestService(t)
	ctx := context.Background()
	admin := signIn(t, svc, fm, "boss@acme.com")
	lan := signIn(t, svc, fm, "lan@example.com")
	minh := signIn(t, svc, fm, "minh@example.com")
	bao := signIn(t, svc, fm, "bao@example.com")

	p, err := svc.CreatePost(ctx, lan, service.CreatePostInput{Title: "Export reports to CSV"})
	if err != nil {
		t.Fatal(err)
	}
	res, err := svc.ToggleFollow(ctx, bao, p.ID)
	if err != nil || !res.Following {
		t.Fatalf("follow: %+v err=%v", res, err)
	}
	got, err := svc.GetPost(ctx, bao, p.ID)
	if err != nil || !got.Following {
		t.Fatalf("get followed post: following=%v err=%v", got.Following, err)
	}
	if got, _ := svc.GetPost(ctx, minh, p.ID); got.Following {
		t.Fatal("minh should not be following")
	}

	// A status change reaches the author, voters, and followers in-app.
	if _, _, err := svc.SetStatus(ctx, admin, p.ID, service.StatusPlanned, "Starting in Q1."); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		user *service.User
		want int
	}{{lan, 1}, {bao, 1}, {minh, 0}, {admin, 0}} {
		page, err := svc.Notifications(ctx, tc.user)
		if err != nil {
			t.Fatal(err)
		}
		if len(page.Notifications) != tc.want {
			t.Fatalf("%s has %d notifications, want %d", tc.user.Email, len(page.Notifications), tc.want)
		}
		if tc.want > 0 {
			n := page.Notifications[0]
			if n.Kind != "status" || n.Status != service.StatusPlanned || n.Read || page.Unread != 1 {
				t.Fatalf("status notification: %+v unread=%d", n, page.Unread)
			}
		}
	}

	// A comment tells the author and the follower, not the commenter.
	if minh, err = svc.UpdateName(ctx, minh, "Minh"); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.CreateComment(ctx, minh, p.ID, "Can't wait for this.", nil); err != nil {
		t.Fatal(err)
	}
	page, err := svc.Notifications(ctx, bao)
	if err != nil {
		t.Fatal(err)
	}
	if len(page.Notifications) != 2 || page.Notifications[0].Kind != "comment" || page.Notifications[0].CommentAuthor != "Minh" {
		t.Fatalf("comment notification: %+v", page.Notifications)
	}
	if page, _ := svc.Notifications(ctx, minh); len(page.Notifications) != 0 {
		t.Fatalf("commenter notified about own comment: %+v", page.Notifications)
	}

	// Opening the inbox marks everything read.
	if page.Unread != 2 {
		t.Fatalf("unread before read = %d, want 2", page.Unread)
	}
	if err := svc.MarkNotificationsRead(ctx, bao); err != nil {
		t.Fatal(err)
	}
	page, err = svc.Notifications(ctx, bao)
	if err != nil {
		t.Fatal(err)
	}
	if page.Unread != 0 || !page.Notifications[0].Read || !page.Notifications[1].Read {
		t.Fatalf("after mark read: unread=%d %+v", page.Unread, page.Notifications)
	}
	// Reading one inbox must not clear another user's unread count.
	if other, err := svc.Notifications(ctx, lan); err != nil || other.Unread != 2 {
		t.Fatalf("lan unread after bao read = %d err=%v", other.Unread, err)
	}

	res, err = svc.ToggleFollow(ctx, bao, p.ID)
	if err != nil || res.Following {
		t.Fatalf("unfollow: %+v err=%v", res, err)
	}
}

func TestNotificationCleanupAndMergeFollowers(t *testing.T) {
	fm := &fakeMail{}
	svc, st := newTestServiceWithStore(t, fm)
	ctx := context.Background()
	admin := signIn(t, svc, fm, "boss@acme.com")
	lan := signIn(t, svc, fm, "lan@example.com")
	minh := signIn(t, svc, fm, "minh@example.com")
	bao := signIn(t, svc, fm, "bao@example.com")

	// Deleting a comment removes the notification it created.
	p, err := svc.CreatePost(ctx, lan, service.CreatePostInput{Title: "Export reports to CSV"})
	if err != nil {
		t.Fatal(err)
	}
	comment, err := svc.CreateComment(ctx, minh, p.ID, "Any update?", nil)
	if err != nil {
		t.Fatal(err)
	}
	if page, _ := svc.Notifications(ctx, lan); len(page.Notifications) != 1 {
		t.Fatalf("want one comment notification, got %+v", page.Notifications)
	}
	if err := svc.DeleteComment(ctx, minh, comment.ID); err != nil {
		t.Fatal(err)
	}
	if page, _ := svc.Notifications(ctx, lan); len(page.Notifications) != 0 {
		t.Fatalf("deleted comment notification survived: %+v", page.Notifications)
	}

	// Deleting a post removes its inbox rows at the database level, not just
	// from the API's posts join.
	if _, _, err := svc.SetStatus(ctx, admin, p.ID, service.StatusPlanned, ""); err != nil {
		t.Fatal(err)
	}
	var beforeDelete int
	if err := st.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM notifications WHERE post_id = ?`, p.ID).Scan(&beforeDelete); err != nil {
		t.Fatal(err)
	}
	if beforeDelete == 0 {
		t.Fatal("expected a notification before deleting the post")
	}
	if err := svc.DeletePost(ctx, admin, p.ID); err != nil {
		t.Fatal(err)
	}
	var afterDelete int
	if err := st.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM notifications WHERE post_id = ?`, p.ID).Scan(&afterDelete); err != nil {
		t.Fatal(err)
	}
	if afterDelete != 0 {
		t.Fatalf("post deletion left %d notifications", afterDelete)
	}

	// A merge moves followers to the survivor, clears the source changelog, and
	// leaves no follows on the hidden duplicate.
	source, err := svc.CreatePost(ctx, lan, service.CreatePostInput{Title: "Dark mode for mobile"})
	if err != nil {
		t.Fatal(err)
	}
	target, err := svc.CreatePost(ctx, minh, service.CreatePostInput{Title: "Dark theme support"})
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := svc.SetStatus(ctx, admin, source.ID, service.StatusDone, "Shipped in v1.0."); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.SetChangelogPublished(ctx, admin, source.ID, true); err != nil {
		t.Fatal(err)
	}
	// Closed ideas can still be followed; the merge must carry that follow over.
	if _, err := svc.ToggleFollow(ctx, bao, source.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.MergePost(ctx, admin, source.ID, target.ID); err != nil {
		t.Fatal(err)
	}
	if got, err := svc.GetPost(ctx, bao, target.ID); err != nil || !got.Following {
		t.Fatalf("target follow = %v err=%v", got.Following, err)
	}
	var sourceFollows int
	if err := st.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM post_follows WHERE post_id = ?`, source.ID).Scan(&sourceFollows); err != nil {
		t.Fatal(err)
	}
	if sourceFollows != 0 {
		t.Fatalf("source still has %d followers", sourceFollows)
	}
	if got, err := svc.GetPost(ctx, admin, source.ID); err != nil || got.ChangelogPublishedAt != nil {
		t.Fatalf("merged source changelog timestamp = %v err=%v", got.ChangelogPublishedAt, err)
	}
	if entries, err := svc.Changelog(ctx); err != nil || len(entries) != 0 {
		t.Fatalf("merged changelog = %+v err=%v", entries, err)
	}
	if _, err := svc.CreateComment(ctx, lan, target.ID, "Still interested.", nil); err != nil {
		t.Fatal(err)
	}
	if page, _ := svc.Notifications(ctx, bao); len(page.Notifications) != 1 || page.Notifications[0].Kind != "comment" {
		t.Fatalf("merged follower notification = %+v", page.Notifications)
	}
}

func TestNotificationInboxLimitIsExplicit(t *testing.T) {
	fm := &fakeMail{}
	svc, st := newTestServiceWithStore(t, fm)
	ctx := context.Background()
	lan := signIn(t, svc, fm, "lan@example.com")
	p, err := svc.CreatePost(ctx, lan, service.CreatePostInput{Title: "Export reports to CSV"})
	if err != nil {
		t.Fatal(err)
	}
	for range 55 {
		if _, err := st.DB.ExecContext(ctx,
			`INSERT INTO notifications (user_id, post_id, kind, status) VALUES (?, ?, 'status', 'done')`,
			lan.ID, p.ID,
		); err != nil {
			t.Fatal(err)
		}
	}
	page, err := svc.Notifications(ctx, lan)
	if err != nil {
		t.Fatal(err)
	}
	if len(page.Notifications) != 50 || page.Unread != 55 {
		t.Fatalf("inbox = %d rows, unread=%d; want 50 rows, unread=55", len(page.Notifications), page.Unread)
	}
}

// Done is a changelog: the newest shipped ideas, not the most voted ones, and
// a short list so the column stays readable.
func TestRoadmapDoneIsRecentAndShort(t *testing.T) {
	fm := &fakeMail{}
	svc, st := newTestServiceWithStore(t, fm)
	ctx := context.Background()
	admin := signIn(t, svc, fm, "boss@acme.com")
	lan := signIn(t, svc, fm, "lan@example.com")

	var ids []int64
	for i := 0; i < 9; i++ {
		p, err := svc.CreatePost(ctx, lan, service.CreatePostInput{
			Title: fmt.Sprintf("Shipped idea number %d", i),
		})
		if err != nil {
			t.Fatal(err)
		}
		if _, _, err := svc.SetStatus(ctx, admin, p.ID, service.StatusDone, ""); err != nil {
			t.Fatal(err)
		}
		ids = append(ids, p.ID)
	}
	// Shipping order is the status-change time (updated_at), not the idea's age.
	for i, id := range ids {
		if _, err := st.DB.ExecContext(ctx, `UPDATE posts SET updated_at = ? WHERE id = ?`, 1000+i, id); err != nil {
			t.Fatal(err)
		}
	}

	rm, err := svc.Roadmap(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(rm.Done) != 8 {
		t.Fatalf("done column has %d ideas, want 8", len(rm.Done))
	}
	for i, p := range rm.Done {
		want := ids[len(ids)-1-i] // most recently shipped first; the oldest of nine is cut
		if p.ID != want {
			t.Fatalf("done[%d] = %d, want %d (recently shipped first)", i, p.ID, want)
		}
	}
}
