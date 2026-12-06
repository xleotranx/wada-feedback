package service_test

import (
	"bytes"
	"context"
	"image"
	"image/png"
	"io"
	"log/slog"
	"testing"

	"wada-feedback/internal/service"
	"wada-feedback/internal/store"
)

func TestStatusUpdateRejectsStaleEditor(t *testing.T) {
	fm := &fakeMail{}
	svc, st := newTestServiceWithStore(t, fm)
	ctx := context.Background()
	admin := signIn(t, svc, fm, "boss@acme.com")
	author := signIn(t, svc, fm, "lan@example.com")

	p, err := svc.CreatePost(ctx, author, service.CreatePostInput{Title: "Concurrent triage"})
	if err != nil {
		t.Fatal(err)
	}
	stale := p.UpdatedAt.Unix()
	// Simulate another admin saving first.
	if _, err := st.DB.ExecContext(ctx, `UPDATE posts SET updated_at = updated_at + 10 WHERE id = ?`, p.ID); err != nil {
		t.Fatal(err)
	}
	_, _, err = svc.UpdateStatus(ctx, admin, p.ID, service.StatusUpdate{
		Status: service.StatusPlanned, ExpectedUpdatedAt: stale,
	})
	assertCode(t, err, "post_changed")

	// Loading the post again gives the current version, which saves fine.
	current, err := svc.GetPost(ctx, admin, p.ID)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := svc.UpdateStatus(ctx, admin, p.ID, service.StatusUpdate{
		Status: service.StatusPlanned, ExpectedUpdatedAt: current.UpdatedAt.Unix(),
	}); err != nil {
		t.Fatal(err)
	}
}

func TestAdminSettingsRejectsStaleVersion(t *testing.T) {
	svc, fm := newTestService(t)
	ctx := context.Background()
	admin := signIn(t, svc, fm, "boss@acme.com")

	first, err := svc.GetAdminSettings(ctx, admin)
	if err != nil {
		t.Fatal(err)
	}
	hero := "First"
	saved, err := svc.UpdateAdminSettings(ctx, admin, service.UpdateSettingsInput{
		HeroTitle: &hero, Version: first.Version,
	})
	if err != nil {
		t.Fatal(err)
	}
	if saved.Version == first.Version {
		t.Fatalf("version did not advance: %q", saved.Version)
	}

	// A second tab still holds the old version.
	stale := "Stale"
	_, err = svc.UpdateAdminSettings(ctx, admin, service.UpdateSettingsInput{
		HeroTitle: &stale, Version: first.Version,
	})
	assertCode(t, err, "settings_changed")

	// Reloading and saving works.
	current := "Current"
	if _, err := svc.UpdateAdminSettings(ctx, admin, service.UpdateSettingsInput{
		HeroTitle: &current, Version: saved.Version,
	}); err != nil {
		t.Fatal(err)
	}
}

func TestUploadRejectsWhenStorageQuotaReached(t *testing.T) {
	st, err := store.Open(context.Background(), ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	fm := &fakeMail{}
	svc := service.New(st, fm, service.Options{
		BaseURL:           "http://localhost:8080",
		SiteName:          "Acme Feedback",
		AdminEmail:        "boss@acme.com",
		SessionSecret:     "test-secret-0123456789abcdef0123456789abcdef",
		UploadsDir:        t.TempDir(),
		StorageQuotaBytes: 100, // uploads stop at 90 bytes
	}, slog.New(slog.NewTextHandler(io.Discard, nil)))
	u := signIn(t, svc, fm, "quota@example.com")

	img := image.NewRGBA(image.Rect(0, 0, 50, 50))
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.UploadAttachment(context.Background(), u, "too-big.png", buf.Bytes()); err == nil {
		t.Fatal("upload should fail once the quota is reached")
	} else {
		assertCode(t, err, "storage_full")
	}
}
