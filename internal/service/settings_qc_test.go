package service_test

import (
	"context"
	"testing"

	"wada-feedback/internal/service"
)

func TestEmbedOriginsRejectCSPDelimiters(t *testing.T) {
	svc, fm := newTestService(t)
	ctx := context.Background()
	admin := signIn(t, svc, fm, "boss@acme.com")

	for _, raw := range []string{
		"https://app.example.com'",
		"https://app.example.com\"",
		"https://app.example.com`",
		"https://app.example.com\\evil",
		"https://app.example.com;frame-src *",
	} {
		v := raw
		if _, err := svc.UpdateAdminSettings(ctx, admin, service.UpdateSettingsInput{EmbedOrigins: &v}); err == nil {
			t.Errorf("embedOrigins %q was accepted", raw)
		}
	}

	ok := "https://app.example.com, https://*.embed.example.com/"
	got, err := svc.UpdateAdminSettings(ctx, admin, service.UpdateSettingsInput{EmbedOrigins: &ok})
	if err != nil {
		t.Fatal(err)
	}
	if got.EmbedOrigins != "https://app.example.com https://*.embed.example.com" {
		t.Fatalf("embedOrigins = %q", got.EmbedOrigins)
	}
}

// The allowlist compares the exact domain after the @; a wildcard would look
// configured while silently blocking every member from that domain.
func TestAllowedDomainsRejectsUnsupportedWildcard(t *testing.T) {
	svc, fm := newTestService(t)
	ctx := context.Background()
	admin := signIn(t, svc, fm, "boss@acme.com")

	for _, raw := range []string{"*.company.com", "company.com, *@corp.example.com"} {
		v := raw
		if _, err := svc.UpdateAdminSettings(ctx, admin, service.UpdateSettingsInput{AllowedDomains: &v}); err == nil {
			t.Errorf("allowedDomains %q was accepted", raw)
		}
	}
	ok := "company.com"
	got, err := svc.UpdateAdminSettings(ctx, admin, service.UpdateSettingsInput{AllowedDomains: &ok})
	if err != nil || got.AllowedDomains != "company.com" {
		t.Fatalf("allowedDomains = %+v err=%v", got, err)
	}
}
