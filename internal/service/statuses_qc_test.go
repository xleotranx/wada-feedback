package service_test

import (
	"context"
	"errors"
	"testing"

	"wada-feedback/internal/service"
)

// A status slug is a public identifier used by board filters and CSV imports.
// Another status must not be able to take that slug as its display name.
func TestStatusNameCannotShadowAnotherStatusSlug(t *testing.T) {
	svc, fm := newTestService(t)
	ctx := context.Background()
	admin := signIn(t, svc, fm, "boss@acme.com")

	if _, err := svc.CreateStatus(ctx, admin, "Next quarter", service.KindPlanned); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.CreateStatus(ctx, admin, "next-quarter", service.KindOpen); !errors.Is(err, service.ErrStatusExists) {
		t.Fatalf("create status named after another slug: %v, want ErrStatusExists", err)
	}

	review, err := svc.CreateStatus(ctx, admin, "Under review", service.KindOpen)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.RenameStatus(ctx, admin, review.Slug, "next-quarter"); !errors.Is(err, service.ErrStatusExists) {
		t.Fatalf("rename status onto another slug: %v, want ErrStatusExists", err)
	}
	// A status may still be renamed to its own slug text.
	if _, err := svc.RenameStatus(ctx, admin, review.Slug, "under-review"); err != nil {
		t.Fatalf("rename to own slug: %v", err)
	}
}
