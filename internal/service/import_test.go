package service_test

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"wada-feedback/internal/service"
)

func TestImportIdeasAndComments(t *testing.T) {
	svc, fm, fw := newTestServiceWithWebhook(t)
	ctx := context.Background()
	admin := signIn(t, svc, fm, "boss@acme.com")
	signIn(t, svc, fm, "lan@example.com")
	signIn(t, svc, fm, "minh@example.com")

	ideas := `Summary,Details,State,Topic,Upvotes,Email,Author,Official Response,Created
"Dark mode","Easier on the eyes.","planned","Design","12","lan@example.com","Lan","We're on it.","2025-01-02"
"CSV export","","shipped","Billing",3,"minh@example.com","Minh","","2025-02-03"
"Odd request","","Someday","",1,"","","",""
`
	comments := `Idea Title,Comment,Email,Author,Created
"Dark mode","Please ship this.","minh@example.com","Minh","2025-01-03"
"CSV export","Works great.","lan@example.com","Lan",""
"Missing idea","Nope","","",""
`
	in := service.ImportInput{Ideas: ideas, Comments: comments}

	preview, err := svc.PreviewImport(ctx, admin, in)
	if err != nil {
		t.Fatal(err)
	}
	if preview.Ideas != 3 || preview.Comments != 2 || preview.Skipped != 1 {
		t.Fatalf("preview counts = %+v, want 3 ideas / 2 comments / 1 skipped", preview)
	}
	if preview.StatusCounts["planned"] != 1 || preview.StatusCounts["done"] != 1 || preview.StatusCounts["open"] != 1 {
		t.Fatalf("preview statuses = %+v", preview.StatusCounts)
	}
	if preview.UnknownStatuses["Someday"] != 1 {
		t.Fatalf("preview unknown statuses = %+v", preview.UnknownStatuses)
	}
	if !slices.Contains(preview.NewCategories, "Design") || !slices.Contains(preview.NewCategories, "Billing") {
		t.Fatalf("preview new categories = %+v", preview.NewCategories)
	}
	foundMissing := false
	for _, e := range preview.Errors {
		if strings.Contains(e, "Missing idea") {
			foundMissing = true
		}
	}
	if !foundMissing {
		t.Fatalf("preview errors = %+v, want the unmatched comment", preview.Errors)
	}
	if page, err := svc.ListPosts(ctx, admin, service.ListInput{Sort: "new"}); err != nil || len(page.Posts) != 0 {
		t.Fatalf("preview wrote posts: %+v err=%v", page, err)
	}

	mailBefore, hookBefore := len(fm.sent), len(fw.events)
	report, err := svc.Import(ctx, admin, in)
	if err != nil {
		t.Fatal(err)
	}
	if report.Ideas != 3 || report.Comments != 2 || report.Skipped != 1 {
		t.Fatalf("import counts = %+v", report)
	}
	if report.CategoriesCreated != 2 || report.UsersCreated != 1 {
		t.Fatalf("import creates = %+v, want 2 categories and 1 author", report)
	}
	if len(fm.sent) != mailBefore || len(fw.events) != hookBefore {
		t.Fatalf("import sent email or webhook: mail %d->%d, hooks %d->%d", mailBefore, len(fm.sent), hookBefore, len(fw.events))
	}

	page, err := svc.ListPosts(ctx, admin, service.ListInput{Sort: "new"})
	if err != nil || len(page.Posts) != 3 {
		t.Fatalf("imported posts: %+v err=%v", page, err)
	}
	byTitle := map[string]service.Post{}
	for _, p := range page.Posts {
		byTitle[p.Title] = p
	}
	dark, ok := byTitle["Dark mode"]
	if !ok {
		t.Fatalf("missing Dark mode: %+v", page.Posts)
	}
	if dark.Status != service.StatusPlanned || dark.StatusKind != service.KindPlanned || dark.Votes != 12 {
		t.Fatalf("dark mode = %+v", dark)
	}
	if dark.Category == nil || dark.Category.Name != "Design" {
		t.Fatalf("dark mode category = %+v", dark.Category)
	}
	if dark.Author.Name != "Lan" {
		t.Fatalf("dark mode author = %+v", dark.Author)
	}
	wantDate := time.Date(2025, 1, 2, 0, 0, 0, 0, time.UTC)
	if !dark.CreatedAt.Equal(wantDate) {
		t.Fatalf("dark mode created = %v, want %v", dark.CreatedAt, wantDate)
	}
	csv, ok := byTitle["CSV export"]
	if !ok || csv.StatusKind != service.KindDone || csv.Votes != 3 || csv.Category == nil || csv.Category.Name != "Billing" {
		t.Fatalf("csv export = %+v", csv)
	}
	// Imported status and response are current state, not invented decisions.
	csvEvents, err := svc.PostEvents(ctx, admin, csv.ID)
	if err != nil || len(csvEvents.Events) != 1 || csvEvents.Events[0].Kind != "created" {
		t.Fatalf("imported events = %+v err=%v, want only created", csvEvents, err)
	}
	odd, ok := byTitle["Odd request"]
	if !ok || odd.StatusKind != service.KindOpen || odd.Status != service.StatusOpen || odd.Author.Name != "Imported feedback" {
		t.Fatalf("odd request = %+v", odd)
	}

	got, err := svc.GetPost(ctx, admin, dark.ID)
	if err != nil || got.Response != "We're on it." || got.Comments != 1 {
		t.Fatalf("dark mode detail = %+v err=%v", got, err)
	}
	commentPage, err := svc.ListComments(ctx, dark.ID, 0)
	cs := commentPage.Comments
	if err != nil || len(cs) != 1 {
		t.Fatalf("dark mode comments = %+v err=%v", cs, err)
	}
	if cs[0].Body != "Please ship this." || cs[0].Author.Name != "Minh" ||
		!cs[0].CreatedAt.Equal(time.Date(2025, 1, 3, 0, 0, 0, 0, time.UTC)) {
		t.Fatalf("imported comment = %+v", cs[0])
	}

	planned, err := svc.ListPosts(ctx, admin, service.ListInput{Status: "planned"})
	if err != nil || len(planned.Posts) != 1 || planned.Posts[0].Title != "Dark mode" {
		t.Fatalf("status filter = %+v err=%v", planned, err)
	}
	design, err := svc.ListPosts(ctx, admin, service.ListInput{Category: "design"})
	if err != nil || len(design.Posts) != 1 || design.Posts[0].Title != "Dark mode" {
		t.Fatalf("category filter = %+v err=%v", design, err)
	}
}

func TestImportDuplicateTitlesSkipComments(t *testing.T) {
	svc, fm := newTestService(t)
	ctx := context.Background()
	admin := signIn(t, svc, fm, "boss@acme.com")
	in := service.ImportInput{
		Ideas: `title,body
"Same","a"
"same","b"
`,
		Comments: `post_title,body
"Same","hello"
`,
	}
	preview, err := svc.PreviewImport(ctx, admin, in)
	if err != nil {
		t.Fatal(err)
	}
	if preview.Ideas != 2 || preview.Comments != 0 || preview.Skipped != 1 {
		t.Fatalf("preview = %+v", preview)
	}
	report, err := svc.Import(ctx, admin, in)
	if err != nil {
		t.Fatal(err)
	}
	if report.Ideas != 2 || report.Comments != 0 || report.Skipped != 1 {
		t.Fatalf("import = %+v", report)
	}
	page, err := svc.ListPosts(ctx, admin, service.ListInput{Sort: "new"})
	if err != nil || len(page.Posts) != 2 {
		t.Fatalf("posts = %+v err=%v", page, err)
	}
}

func TestImportValidationAndPermissions(t *testing.T) {
	svc, fm := newTestService(t)
	ctx := context.Background()
	admin := signIn(t, svc, fm, "boss@acme.com")
	member := signIn(t, svc, fm, "lan@example.com")

	if _, err := svc.PreviewImport(ctx, member, service.ImportInput{Ideas: "title\nhello"}); !errors.Is(err, service.ErrForbidden) {
		t.Fatalf("member preview: %v", err)
	}
	if _, err := svc.Import(ctx, member, service.ImportInput{Ideas: "title\nhello"}); !errors.Is(err, service.ErrForbidden) {
		t.Fatalf("member import: %v", err)
	}
	if _, err := svc.PreviewImport(ctx, admin, service.ImportInput{}); err == nil {
		t.Fatal("missing ideas CSV should fail")
	} else {
		assertCode(t, err, "invalid_import")
	}
	if _, err := svc.PreviewImport(ctx, admin, service.ImportInput{Ideas: "body\nhello"}); err == nil {
		t.Fatal("missing title column should fail")
	} else {
		assertCode(t, err, "invalid_import")
	}
	if _, err := svc.Import(ctx, admin, service.ImportInput{
		Ideas: "title\nhello", Comments: "body\nhello",
	}); err == nil {
		t.Fatal("comments without post_title should fail")
	} else {
		assertCode(t, err, "invalid_import")
	}
}

func TestMergeImportedVotes(t *testing.T) {
	svc, fm := newTestService(t)
	ctx := context.Background()
	admin := signIn(t, svc, fm, "boss@acme.com")
	in := service.ImportInput{Ideas: "title,votes\nMerged target,10\nMerged source,5\n"}
	if _, err := svc.Import(ctx, admin, in); err != nil {
		t.Fatal(err)
	}
	page, err := svc.ListPosts(ctx, admin, service.ListInput{Sort: "new"})
	if err != nil {
		t.Fatal(err)
	}
	byTitle := map[string]service.Post{}
	for _, p := range page.Posts {
		byTitle[p.Title] = p
	}
	target, source := byTitle["Merged target"], byTitle["Merged source"]
	if target.ID == 0 || source.ID == 0 {
		t.Fatalf("imported posts = %+v", page.Posts)
	}
	if _, err := svc.MergePost(ctx, admin, source.ID, target.ID); err != nil {
		t.Fatal(err)
	}
	got, err := svc.GetPost(ctx, admin, target.ID)
	if err != nil || got.Votes != 15 {
		t.Fatalf("merged votes = %+v err=%v, want 15", got, err)
	}
}

func TestImportRealExportHeaders(t *testing.T) {
	svc, fm := newTestService(t)
	ctx := context.Background()
	admin := signIn(t, svc, fm, "boss@acme.com")
	signIn(t, svc, fm, "lan@example.com")
	in := service.ImportInput{
		Ideas: `Post Title,Post Content,Upvote Count,Creation Date,Author's Email,Board Name,Post Status
"Featurebase style","Details","9","2025-01-05","lan@example.com","Billing","Shipped"
`,
		Comments: `Post Title,Comment,Author's Email,Author,Date created
"Featurebase style","Please ship.","lan@example.com","Lan","2025-01-06"
`,
	}
	preview, err := svc.PreviewImport(ctx, admin, in)
	if err != nil {
		t.Fatal(err)
	}
	if preview.Ideas != 1 || preview.Comments != 1 || preview.StatusCounts["done"] != 1 {
		t.Fatalf("preview = %+v", preview)
	}
	if !slices.Contains(preview.NewCategories, "Billing") {
		t.Fatalf("categories = %+v", preview.NewCategories)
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
	if p.Votes != 9 || p.StatusKind != service.KindDone || p.Category == nil || p.Category.Name != "Billing" {
		t.Fatalf("imported post = %+v", p)
	}
	if !p.CreatedAt.Equal(time.Date(2025, 1, 5, 0, 0, 0, 0, time.UTC)) {
		t.Fatalf("created = %v", p.CreatedAt)
	}
	commentPage, err := svc.ListComments(ctx, p.ID, 0)
	cs := commentPage.Comments
	if err != nil || len(cs) != 1 || cs[0].Body != "Please ship." || cs[0].Author.Name != "Lan" {
		t.Fatalf("comments = %+v err=%v", cs, err)
	}
}

func TestImportExcelDatesAndWarnings(t *testing.T) {
	svc, fm := newTestService(t)
	ctx := context.Background()
	admin := signIn(t, svc, fm, "boss@acme.com")
	in := service.ImportInput{Ideas: `title,created_at
"Excel date","45658"
"Bad date","not-a-date"
`}
	preview, err := svc.PreviewImport(ctx, admin, in)
	if err != nil || preview.Ideas != 2 {
		t.Fatalf("preview = %+v err=%v", preview, err)
	}
	if len(preview.Warnings) != 1 || !strings.Contains(preview.Warnings[0], "not recognized") {
		t.Fatalf("warnings = %+v", preview.Warnings)
	}
	report, err := svc.Import(ctx, admin, in)
	if err != nil || report.Ideas != 2 || len(report.Warnings) != 1 {
		t.Fatalf("import = %+v err=%v", report, err)
	}
	page, err := svc.ListPosts(ctx, admin, service.ListInput{Sort: "new"})
	if err != nil {
		t.Fatal(err)
	}
	byTitle := map[string]service.Post{}
	for _, p := range page.Posts {
		byTitle[p.Title] = p
	}
	if got := byTitle["Excel date"].CreatedAt; !got.Equal(time.Date(2025, 1, 1, 0, 0, 0, 0, time.UTC)) {
		t.Fatalf("excel date = %v", got)
	}
	if _, ok := byTitle["Bad date"]; !ok {
		t.Fatalf("bad date post missing: %+v", page.Posts)
	}
}

func TestImportRowLimit(t *testing.T) {
	svc, fm := newTestService(t)
	ctx := context.Background()
	admin := signIn(t, svc, fm, "boss@acme.com")
	var b strings.Builder
	b.WriteString("title\n")
	for i := 0; i < 2001; i++ {
		fmt.Fprintf(&b, "Idea %d\n", i)
	}
	_, err := svc.PreviewImport(ctx, admin, service.ImportInput{Ideas: b.String()})
	if err == nil {
		t.Fatal("too many rows should fail")
	}
	assertCode(t, err, "import_too_large")
}

func TestImportJoinedCommentColumns(t *testing.T) {
	svc, fm := newTestService(t)
	ctx := context.Background()
	admin := signIn(t, svc, fm, "boss@acme.com")
	in := service.ImportInput{
		Ideas: "title,body\nJoined idea,Post body\n",
		Comments: `Post Title,Post Content,Comment,Post Author,Author
"Joined idea","post body copy","actual comment","Post Author Name","Comment Author"
`,
	}
	report, err := svc.Import(ctx, admin, in)
	if err != nil || report.Ideas != 1 || report.Comments != 1 {
		t.Fatalf("import = %+v err=%v", report, err)
	}
	page, err := svc.ListPosts(ctx, admin, service.ListInput{Sort: "new"})
	if err != nil || len(page.Posts) != 1 {
		t.Fatalf("posts = %+v err=%v", page, err)
	}
	commentPage, err := svc.ListComments(ctx, page.Posts[0].ID, 0)
	cs := commentPage.Comments
	if err != nil || len(cs) != 1 {
		t.Fatalf("comments = %+v err=%v", cs, err)
	}
	if cs[0].Body != "actual comment" || cs[0].Author.Name != "Comment Author" {
		t.Fatalf("joined comment = %+v", cs[0])
	}
}

func TestImportBlankLineRowNumbers(t *testing.T) {
	svc, fm := newTestService(t)
	ctx := context.Background()
	admin := signIn(t, svc, fm, "boss@acme.com")
	in := service.ImportInput{Ideas: `title,created_at

"Bad date","not-a-date"
`}
	preview, err := svc.PreviewImport(ctx, admin, in)
	if err != nil {
		t.Fatal(err)
	}
	if len(preview.Warnings) != 1 || !strings.Contains(preview.Warnings[0], "row 3") {
		t.Fatalf("warnings = %+v, want row 3", preview.Warnings)
	}
}
