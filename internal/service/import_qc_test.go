package service_test

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"testing"
	"time"

	"wada-feedback/internal/service"
)

func TestImportVoteCountsAreBounded(t *testing.T) {
	svc, fm := newTestService(t)
	ctx := context.Background()
	admin := signIn(t, svc, fm, "boss@acme.com")
	in := service.ImportInput{Ideas: `title,votes
"Huge one",9223372036854775807
"Huge two",9223372036854775807
"Negative",-5
`}
	preview, err := svc.PreviewImport(ctx, admin, in)
	if err != nil {
		t.Fatal(err)
	}
	if len(preview.Warnings) != 3 {
		t.Fatalf("warnings = %+v, want three vote warnings", preview.Warnings)
	}
	for _, w := range preview.Warnings {
		if !strings.Contains(w, "vote count") {
			t.Fatalf("warning = %q, want vote count", w)
		}
	}
	report, err := svc.Import(ctx, admin, in)
	if err != nil {
		t.Fatal(err)
	}
	if report.Ideas != 3 {
		t.Fatalf("ideas = %d", report.Ideas)
	}
	page, err := svc.ListPosts(ctx, admin, service.ListInput{Sort: "new"})
	if err != nil {
		t.Fatal(err)
	}
	byTitle := map[string]service.Post{}
	for _, p := range page.Posts {
		byTitle[p.Title] = p
	}
	if got := byTitle["Huge one"].Votes; got != 1_000_000_000 {
		t.Fatalf("huge votes = %d, want the cap", got)
	}
	if got := byTitle["Negative"].Votes; got != 0 {
		t.Fatalf("negative votes = %d, want 0", got)
	}

	// Merging imported totals must stay inside int64; an unbounded import used
	// to turn vote_count into a REAL and break the merge itself.
	if _, err := svc.MergePost(ctx, admin, byTitle["Huge one"].ID, byTitle["Huge two"].ID); err != nil {
		t.Fatalf("merge: %v", err)
	}
	got, err := svc.GetPost(ctx, admin, byTitle["Huge two"].ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Votes != 2_000_000_000 {
		t.Fatalf("merged votes = %d, want 2000000000", got.Votes)
	}
	if _, err := svc.ListPosts(ctx, admin, service.ListInput{Sort: "top"}); err != nil {
		t.Fatalf("list after merge: %v", err)
	}
}

func TestImportKeepsDistinctCategoriesWithSharedSlug(t *testing.T) {
	svc, fm := newTestService(t)
	ctx := context.Background()
	admin := signIn(t, svc, fm, "boss@acme.com")
	in := service.ImportInput{Ideas: `title,category
"C support","C"
"C plus plus","C++"
"C sharp","C#"
`}
	preview, err := svc.PreviewImport(ctx, admin, in)
	if err != nil {
		t.Fatal(err)
	}
	if len(preview.NewCategories) != 3 {
		t.Fatalf("preview categories = %+v, want three", preview.NewCategories)
	}
	report, err := svc.Import(ctx, admin, in)
	if err != nil {
		t.Fatal(err)
	}
	if report.CategoriesCreated != 3 {
		t.Fatalf("categories created = %d, want 3 (preview said %+v)", report.CategoriesCreated, preview.NewCategories)
	}
	page, err := svc.ListPosts(ctx, admin, service.ListInput{Sort: "new"})
	if err != nil {
		t.Fatal(err)
	}
	byTitle := map[string]service.Post{}
	for _, p := range page.Posts {
		byTitle[p.Title] = p
	}
	for title, want := range map[string]string{"C support": "C", "C plus plus": "C++", "C sharp": "C#"} {
		p := byTitle[title]
		if p.Category == nil || p.Category.Name != want {
			t.Fatalf("%q category = %+v, want %q", title, p.Category, want)
		}
	}
}

func TestImportCommentFallbackNotInFuture(t *testing.T) {
	svc, fm := newTestService(t)
	ctx := context.Background()
	admin := signIn(t, svc, fm, "boss@acme.com")
	var comments strings.Builder
	comments.WriteString("post_title,body\n")
	for i := 0; i < 200; i++ {
		fmt.Fprintf(&comments, "\"Recent idea\",\"comment %d\"\n", i)
	}
	in := service.ImportInput{Ideas: "title\nRecent idea\n", Comments: comments.String()}
	if _, err := svc.Import(ctx, admin, in); err != nil {
		t.Fatal(err)
	}
	page, err := svc.ListPosts(ctx, admin, service.ListInput{Sort: "new"})
	if err != nil || len(page.Posts) != 1 {
		t.Fatalf("posts = %+v err=%v", page, err)
	}
	var cs []service.Comment
	before := int64(0)
	for {
		cp, err := svc.ListComments(ctx, page.Posts[0].ID, before)
		if err != nil {
			t.Fatal(err)
		}
		cs = append(cs, cp.Comments...)
		if cp.Next == "" {
			break
		}
		if before, err = strconv.ParseInt(cp.Next, 10, 64); err != nil {
			t.Fatal(err)
		}
		if len(cs) > 500 {
			t.Fatal("comment pagination did not terminate")
		}
	}
	if len(cs) != 200 {
		t.Fatalf("comments = %d, want 200", len(cs))
	}
	now := time.Now()
	for _, c := range cs {
		if c.CreatedAt.After(now) {
			t.Fatalf("comment date %v is in the future", c.CreatedAt)
		}
	}
}

func TestImportDuplicateHeadersWarn(t *testing.T) {
	svc, fm := newTestService(t)
	ctx := context.Background()
	admin := signIn(t, svc, fm, "boss@acme.com")
	in := service.ImportInput{Ideas: "title,idea,body\n\"First title\",\"Second title\",\"Some body\"\n"}
	preview, err := svc.PreviewImport(ctx, admin, in)
	if err != nil {
		t.Fatal(err)
	}
	if preview.Ideas != 1 || len(preview.Warnings) != 1 || !strings.Contains(preview.Warnings[0], "duplicate title") {
		t.Fatalf("preview = %+v", preview)
	}
	if _, err := svc.Import(ctx, admin, in); err != nil {
		t.Fatal(err)
	}
	page, err := svc.ListPosts(ctx, admin, service.ListInput{Sort: "new"})
	if err != nil || len(page.Posts) != 1 {
		t.Fatalf("posts = %+v err=%v", page, err)
	}
	if page.Posts[0].Title != "First title" {
		t.Fatalf("title = %q, want the first title column", page.Posts[0].Title)
	}
}

func TestImportEpochTimestampUnits(t *testing.T) {
	svc, fm := newTestService(t)
	ctx := context.Background()
	admin := signIn(t, svc, fm, "boss@acme.com")
	in := service.ImportInput{Ideas: `title,created_at
"Seconds",1735689600
"Milliseconds",1735689600000
"Microseconds",1735689600000000
"Nanoseconds",1735689600000000000
`}
	report, err := svc.Import(ctx, admin, in)
	if err != nil || report.Ideas != 4 {
		t.Fatalf("import = %+v err=%v", report, err)
	}
	page, err := svc.ListPosts(ctx, admin, service.ListInput{Sort: "new"})
	if err != nil {
		t.Fatal(err)
	}
	want := time.Date(2025, 1, 1, 0, 0, 0, 0, time.UTC)
	for _, p := range page.Posts {
		if !p.CreatedAt.Equal(want) {
			t.Fatalf("%q created = %v, want %v", p.Title, p.CreatedAt, want)
		}
	}
}

func TestImportInvalidAuthorEmailWarns(t *testing.T) {
	svc, fm := newTestService(t)
	ctx := context.Background()
	admin := signIn(t, svc, fm, "boss@acme.com")
	in := service.ImportInput{Ideas: `title,author_email,author_name
"Mail typo","not-an-email","Lan"
`}
	preview, err := svc.PreviewImport(ctx, admin, in)
	if err != nil {
		t.Fatal(err)
	}
	if len(preview.Warnings) != 1 || !strings.Contains(preview.Warnings[0], "author email") {
		t.Fatalf("warnings = %+v, want an author email warning", preview.Warnings)
	}
	report, err := svc.Import(ctx, admin, in)
	if err != nil || report.Ideas != 1 {
		t.Fatalf("import = %+v err=%v", report, err)
	}
	page, err := svc.ListPosts(ctx, admin, service.ListInput{Sort: "new"})
	if err != nil || len(page.Posts) != 1 {
		t.Fatalf("posts = %+v err=%v", page, err)
	}
	if page.Posts[0].Author.Name != "Lan" {
		t.Fatalf("author = %+v, want Lan", page.Posts[0].Author)
	}
}

func TestImportBOMAndCRLFFiles(t *testing.T) {
	svc, fm := newTestService(t)
	ctx := context.Background()
	admin := signIn(t, svc, fm, "boss@acme.com")
	in := service.ImportInput{
		Ideas:    "\ufeffPost Title,Post Content,Upvotes\r\n\"Camera, please\",\"Line one\r\nLine two\",\"1,234\"\r\n",
		Comments: "\ufeffPost Title,Comment\r\n\"Camera, please\",\"Me too\"\r\n",
	}
	preview, err := svc.PreviewImport(ctx, admin, in)
	if err != nil {
		t.Fatal(err)
	}
	if preview.Ideas != 1 || preview.Comments != 1 {
		t.Fatalf("preview = %+v", preview)
	}
	report, err := svc.Import(ctx, admin, in)
	if err != nil || report.Ideas != 1 || report.Comments != 1 {
		t.Fatalf("import = %+v err=%v", report, err)
	}
	page, err := svc.ListPosts(ctx, admin, service.ListInput{Sort: "new"})
	if err != nil || len(page.Posts) != 1 {
		t.Fatalf("posts = %+v err=%v", page, err)
	}
	p := page.Posts[0]
	if p.Title != "Camera, please" || p.Votes != 1234 || p.Comments != 1 {
		t.Fatalf("imported post = %+v", p)
	}
	got, err := svc.GetPost(ctx, admin, p.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Body != "Line one\nLine two" {
		t.Fatalf("body = %q, want the quoted newline", got.Body)
	}
}

func TestImportRejectsNonUTF8(t *testing.T) {
	svc, fm := newTestService(t)
	ctx := context.Background()
	admin := signIn(t, svc, fm, "boss@acme.com")
	_, err := svc.PreviewImport(ctx, admin, service.ImportInput{Ideas: "title\ncaf\xe9\n"})
	assertCode(t, err, "invalid_import")
}

func TestImportSkipsOverlongCommentPostTitle(t *testing.T) {
	svc, fm := newTestService(t)
	ctx := context.Background()
	admin := signIn(t, svc, fm, "boss@acme.com")
	in := service.ImportInput{
		Ideas:    "title\nAn idea\n",
		Comments: "post_title,body\n" + strings.Repeat("x", 201) + ",hello\n",
	}
	preview, err := svc.PreviewImport(ctx, admin, in)
	if err != nil {
		t.Fatal(err)
	}
	if preview.Skipped != 1 {
		t.Fatalf("skipped = %d, want 1", preview.Skipped)
	}
	if len(preview.Errors) != 1 || !strings.Contains(preview.Errors[0], "post_title is longer") {
		t.Fatalf("errors = %+v", preview.Errors)
	}
}
