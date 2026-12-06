package service_test

import (
	"context"
	"errors"
	"testing"

	"wada-feedback/internal/service"
)

// Demoting ADMIN_EMAIL in the UI did not stick: the next sign-in promoted the
// account again. Refuse the demotion and point at the environment instead.
func TestBootstrapAdminCannotBeDemoted(t *testing.T) {
	svc, fm := newTestService(t)
	ctx := context.Background()
	admin := signIn(t, svc, fm, "boss@acme.com")

	if _, err := svc.SetUserRole(ctx, admin, admin.ID, false); !errors.Is(err, service.ErrBootstrapAdmin) {
		t.Fatalf("SetUserRole error = %v, want ErrBootstrapAdmin", err)
	}

	users, err := svc.ListUsers(ctx, admin)
	if err != nil {
		t.Fatal(err)
	}
	for _, u := range users {
		if u.ID == admin.ID && !u.IsAdmin {
			t.Fatal("bootstrap admin was demoted")
		}
	}
}
