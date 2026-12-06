package service_test

import (
	"bytes"
	"context"
	"encoding/csv"
	"strconv"
	"strings"
	"testing"

	"wada-feedback/internal/service"
)

func TestPageMetaAndSitemap(t *testing.T) {
	svc, fm := newTestService(t)
	ctx := context.Background()
	admin := signIn(t, svc, fm, "boss@acme.com")
	lan := signIn(t, svc, fm, "lan@example.com")
	p, err := svc.CreatePost(ctx, lan, service.CreatePostInput{Title: "Dark <mode>", Body: "**Night** shifts hurt my eyes."})
	if err != nil {
		t.Fatal(err)
	}

	m := svc.PageMetaFor(ctx, "/p/"+itoa(p.ID)+"-dark-mode")
	if m.Title != "Dark <mode> · Acme Feedback" || m.Type != "article" {
		t.Fatalf("idea meta = %+v", m)
	}
	if !strings.Contains(m.Description, "Open · 1 vote — Night shifts hurt my eyes.") {
		t.Fatalf("description = %q", m.Description)
	}
	if got := svc.PageMetaFor(ctx, "/p/999999"); got.Type != "website" || got.Title != "Acme Feedback" {
		t.Fatalf("missing idea should fall back to the site: %+v", got)
	}

	sm, err := svc.Sitemap(ctx)
	if err != nil || len(sm) != 4 || !strings.HasSuffix(sm[3].Loc, "/p/"+itoa(p.ID)+"-dark-mode") {
		t.Fatalf("sitemap = %+v, %v", sm, err)
	}
	if !strings.Contains(svc.RobotsTxt(ctx), "Sitemap: http://localhost:8080/sitemap.xml") {
		t.Fatal("public robots.txt should point at the sitemap")
	}

	// A private workspace leaks no idea titles to crawlers.
	on := true
	if _, err := svc.UpdateAdminSettings(ctx, admin, service.UpdateSettingsInput{PrivateBoard: &on}); err != nil {
		t.Fatal(err)
	}
	m = svc.PageMetaFor(ctx, "/p/"+itoa(p.ID))
	if strings.Contains(m.Title, "Dark") || !m.NoIndex {
		t.Fatalf("private meta = %+v", m)
	}
	if _, err := svc.Sitemap(ctx); err == nil {
		t.Fatal("private sitemap should be refused")
	}
	if !strings.Contains(svc.RobotsTxt(ctx), "Disallow: /\n") {
		t.Fatal("private robots.txt should disallow everything")
	}
}

func TestExportCSV(t *testing.T) {
	svc, fm := newTestService(t)
	ctx := context.Background()
	admin := signIn(t, svc, fm, "boss@acme.com")
	lan := signIn(t, svc, fm, "lan@example.com")
	p, _ := svc.CreatePost(ctx, lan, service.CreatePostInput{Title: "=HYPERLINK(\"x\")", Body: "body"})
	if _, err := svc.CreateComment(ctx, lan, p.ID, "-1 from me", nil); err != nil {
		t.Fatal(err)
	}

	if err := svc.ExportCSV(ctx, lan, "ideas", &bytes.Buffer{}); err == nil {
		t.Fatal("members must not export")
	}
	var buf bytes.Buffer
	if err := svc.ExportCSV(ctx, admin, "ideas", &buf); err != nil {
		t.Fatal(err)
	}
	rows, err := csv.NewReader(&buf).ReadAll()
	if err != nil || len(rows) != 2 {
		t.Fatalf("ideas csv = %v, %v", rows, err)
	}
	if rows[0][0] != "title" || rows[1][0] != `'=HYPERLINK("x")` || rows[1][5] != "lan@example.com" {
		t.Fatalf("ideas row = %v", rows[1])
	}

	buf.Reset()
	if err := svc.ExportCSV(ctx, admin, "comments", &buf); err != nil {
		t.Fatal(err)
	}
	rows, _ = csv.NewReader(&buf).ReadAll()
	if len(rows) != 2 || rows[1][1] != "'-1 from me" {
		t.Fatalf("comments csv = %v", rows)
	}
}

func itoa(n int64) string { return strconv.FormatInt(n, 10) }
