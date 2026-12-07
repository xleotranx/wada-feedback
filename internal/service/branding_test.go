package service_test

import (
	"bytes"
	"context"
	"image"
	"image/color"
	"image/png"
	"strings"
	"testing"

	"wada-feedback/internal/service"
)

func TestBranding(t *testing.T) {
	svc, fm := newTestService(t)
	ctx := context.Background()
	admin := signIn(t, svc, fm, "boss@acme.com")
	lan := signIn(t, svc, fm, "lan@example.com")

	st, _ := svc.GetAdminSettings(ctx, admin)
	bad := "red"
	if _, err := svc.UpdateAdminSettings(ctx, admin, service.UpdateSettingsInput{AccentColor: &bad, Version: st.Version}); err == nil {
		t.Fatal("named colours must be rejected")
	}
	good := " #0EA5E9 "
	st, err := svc.UpdateAdminSettings(ctx, admin, service.UpdateSettingsInput{AccentColor: &good, Version: st.Version})
	if err != nil || st.AccentColor != "#0ea5e9" {
		t.Fatalf("accent = %q err=%v", st.AccentColor, err)
	}
	site, _ := svc.GetPublicSite(ctx, nil)
	if site.AccentColor != "#0ea5e9" || site.LogoURL != "" {
		t.Fatalf("public site = %+v", site)
	}

	img := image.NewNRGBA(image.Rect(0, 0, 1200, 300))
	for x := 0; x < 1200; x++ {
		img.Set(x, 150, color.NRGBA{R: 255, A: 255})
	}
	var buf bytes.Buffer
	_ = png.Encode(&buf, img)
	if _, err := svc.SetLogo(ctx, lan, buf.Bytes()); err == nil {
		t.Fatal("members must not set the logo")
	}
	if _, err := svc.SetLogo(ctx, admin, []byte("<svg onload=alert(1)>")); err == nil {
		t.Fatal("non-raster logo accepted")
	}
	st, err = svc.SetLogo(ctx, admin, buf.Bytes())
	if err != nil || !strings.HasPrefix(st.LogoURL, "/api/site/logo?v=") {
		t.Fatalf("logo url = %q err=%v", st.LogoURL, err)
	}
	cfg, format, err := image.DecodeConfig(bytes.NewReader(svc.Logo(ctx)))
	if err != nil || format != "png" || cfg.Width != 512 || cfg.Height != 128 {
		t.Fatalf("stored logo = %v %dx%d err=%v", format, cfg.Width, cfg.Height, err)
	}
	if st, _ = svc.RemoveLogo(ctx, admin); st.LogoURL != "" || svc.Logo(ctx) != nil {
		t.Fatal("logo not removed")
	}
}
