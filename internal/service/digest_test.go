package service_test

import (
	"context"
	"strings"
	"testing"
	"time"

	"wada-feedback/internal/service"
)

func TestWeeklyDigest(t *testing.T) {
	svc, fm := newTestService(t)
	ctx := context.Background()
	admin := signIn(t, svc, fm, "boss@acme.com")
	lan := signIn(t, svc, fm, "lan@example.com")
	p, _ := svc.CreatePost(ctx, lan, service.CreatePostInput{Title: "Dark mode please"})
	if _, err := svc.ToggleVote(ctx, admin, p.ID); err != nil {
		t.Fatal(err)
	}
	sent := func() int { fm.mu.Lock(); defer fm.mu.Unlock(); return len(fm.sent) }

	// Off: nothing happens.
	if n, err := svc.SendDigestIfDue(ctx); err != nil || n != 0 {
		t.Fatalf("off: n=%d err=%v", n, err)
	}
	on := true
	st, _ := svc.GetAdminSettings(ctx, admin)
	if _, err := svc.UpdateAdminSettings(ctx, admin, service.UpdateSettingsInput{WeeklyDigest: &on, Version: st.Version}); err != nil {
		t.Fatal(err)
	}
	// The first check only starts the clock.
	before := sent()
	if n, _ := svc.SendDigestIfDue(ctx); n != 0 || sent() != before {
		t.Fatal("digest must not go out the moment it is turned on")
	}
	if n, _ := svc.SendDigestIfDue(ctx); n != 0 {
		t.Fatal("digest must wait a week")
	}

	later := time.Now().Add(7*24*time.Hour + time.Minute)
	svc.Now = func() time.Time { return later }
	n, err := svc.SendDigestIfDue(ctx)
	if err != nil || n != 1 {
		t.Fatalf("due: n=%d err=%v", n, err)
	}
	fm.mu.Lock()
	m := fm.sent[len(fm.sent)-1]
	fm.mu.Unlock()
	if m.To != "boss@acme.com" || !strings.Contains(m.Subject, "Your week") || !strings.Contains(m.Body, "/admin/insights") {
		t.Fatalf("digest = %+v", m)
	}
	if n, _ := svc.SendDigestIfDue(ctx); n != 0 {
		t.Fatal("digest must not repeat within the week")
	}

	if err := svc.SendDigestPreview(ctx, lan); err == nil {
		t.Fatal("members must not get previews")
	}
	svc.Now = time.Now
	if err := svc.SendDigestPreview(ctx, admin); err != nil {
		t.Fatal(err)
	}
	fm.mu.Lock()
	m = fm.sent[len(fm.sent)-1]
	fm.mu.Unlock()
	if !strings.Contains(m.Body, "Dark mode please") || !strings.Contains(m.Body, "New ideas:    1") {
		t.Fatalf("preview body:\n%s", m.Body)
	}
}

func TestDeliveriesNeedsAdmin(t *testing.T) {
	svc, fm := newTestService(t)
	ctx := context.Background()
	admin := signIn(t, svc, fm, "boss@acme.com")
	lan := signIn(t, svc, fm, "lan@example.com")
	if _, err := svc.Deliveries(ctx, lan); err == nil {
		t.Fatal("members must not see deliveries")
	}
	d, err := svc.Deliveries(ctx, admin)
	if err != nil || d.MailTracked || d.WebhookTracked || d.MailQueue == nil {
		t.Fatalf("d=%+v err=%v", d, err)
	}
}
