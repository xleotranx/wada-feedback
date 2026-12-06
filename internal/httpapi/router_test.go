package httpapi_test

import (
	"bytes"
	"context"
	"encoding/json"
	"image"
	"image/color"
	"image/png"
	"io"
	"log/slog"
	"mime/multipart"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"regexp"
	"strings"
	"testing"
	"testing/fstest"

	"wada-feedback/internal/httpapi"
	"wada-feedback/internal/mail"
	"wada-feedback/internal/service"
	"wada-feedback/internal/store"
)

type captureMail struct{ last mail.Message }

func (c *captureMail) Send(_ context.Context, m mail.Message) error {
	c.last = m
	return nil
}

var verifyRe = regexp.MustCompile(`/signin/check#(\S+)`)

// parseVerifyLink pulls the token and redirect out of the email fragment.
func parseVerifyLink(t *testing.T, body string) (token, redirect string) {
	t.Helper()
	m := verifyRe.FindStringSubmatch(body)
	if len(m) < 2 {
		t.Fatalf("no verify link in %q", body)
	}
	q, err := url.ParseQuery(m[1])
	if err != nil {
		t.Fatal(err)
	}
	return q.Get("token"), q.Get("redirect")
}

// completeSignIn redeems the email token with the intent cookie the client
// received when requesting the link.
func completeSignIn(t *testing.T, client *http.Client, base, body string) string {
	t.Helper()
	token, redirect := parseVerifyLink(t, body)
	payload, _ := json.Marshal(map[string]string{"token": token, "redirect": redirect})
	req, err := http.NewRequest("POST", base+"/api/auth/verify", bytes.NewReader(payload))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/json")
	res, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		b, _ := io.ReadAll(res.Body)
		t.Fatalf("verify: %d %s", res.StatusCode, b)
	}
	var out struct {
		Redirect string `json:"redirect"`
	}
	_ = json.NewDecoder(res.Body).Decode(&out)
	return out.Redirect
}

func TestHTTPFlow(t *testing.T) {
	st, err := store.Open(context.Background(), ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()

	cm := &captureMail{}
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	svc := service.New(st, cm, service.Options{
		BaseURL: "http://example.test", SiteName: "Acme", AdminEmail: "admin@acme.com",
		SessionSecret: "test-secret-0123456789abcdef0123456789abcdef",
		UploadsDir:    t.TempDir(),
	}, log)

	static := fstest.MapFS{"index.html": {Data: []byte("<!doctype html><title>SPA</title>")}}
	ts := httptest.NewServer(httpapi.NewRouter(httpapi.Options{
		Service: svc, DB: st.DB, Log: log, Static: static,
	}))
	defer ts.Close()

	jar, _ := cookiejar.New(nil)
	client := &http.Client{
		Jar: jar,
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}

	do := func(method, path string, body any) (*http.Response, map[string]any) {
		t.Helper()
		var rdr io.Reader
		if body != nil {
			b, _ := json.Marshal(body)
			rdr = bytes.NewReader(b)
		}
		req, err := http.NewRequest(method, ts.URL+path, rdr)
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Content-Type", "application/json")
		res, err := client.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		var out map[string]any
		_ = json.NewDecoder(res.Body).Decode(&out)
		return res, out
	}

	// Health check + SPA fallback on a client route.
	if res, _ := do("GET", "/healthz", nil); res.StatusCode != 200 {
		t.Fatalf("healthz: %d", res.StatusCode)
	}
	if res, _ := do("GET", "/p/42-dark-mode", nil); res.StatusCode != 200 {
		t.Fatalf("spa fallback: %d", res.StatusCode)
	}

	// CSRF guard: POST without Content-Type: application/json is rejected with 415.
	formReq, _ := http.NewRequest("POST", ts.URL+"/api/auth/logout", bytes.NewBufferString("a=1"))
	formReq.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	if res, err := client.Do(formReq); err != nil || res.StatusCode != http.StatusUnsupportedMediaType {
		t.Fatalf("csrf guard: %v %+v", err, res)
	}

	// Visitor cannot create a post, follow, or read member activity (401).
	if res, _ := do("POST", "/api/posts", map[string]string{"title": "Export to CSV"}); res.StatusCode != 401 {
		t.Fatalf("unauth create: %d", res.StatusCode)
	}
	if res, _ := do("POST", "/api/posts/1/follow", nil); res.StatusCode != 401 {
		t.Fatalf("unauth follow: %d", res.StatusCode)
	}
	if res, _ := do("GET", "/api/me/activity", nil); res.StatusCode != 401 {
		t.Fatalf("unauth activity: %d", res.StatusCode)
	}

	// Sign in via magic link.
	if res, _ := do("POST", "/api/auth/magic-link", map[string]string{"email": "lan@example.com", "redirect": "/new"}); res.StatusCode != 200 {
		t.Fatalf("magic-link: %d", res.StatusCode)
	}
	if redirect := completeSignIn(t, client, ts.URL, cm.last.Body); redirect != "/welcome?redirect="+url.QueryEscape("/new") {
		t.Fatalf("verify redirect = %q", redirect)
	}

	// Set display name, create post, comment, and read back.
	if res, _ := do("PATCH", "/api/me", map[string]string{"name": "Lan"}); res.StatusCode != 200 {
		t.Fatalf("patch me: %d", res.StatusCode)
	}
	// A notify-only PATCH must not wipe the display name.
	if res, got := do("PATCH", "/api/me", map[string]any{"notify": false}); res.StatusCode != 200 {
		t.Fatalf("patch notify: %d", res.StatusCode)
	} else if u := got["user"].(map[string]any); u["name"] != "Lan" || u["notify"] != false {
		t.Fatalf("notify-only patch: name=%v notify=%v", u["name"], u["notify"])
	}
	res, created := do("POST", "/api/posts", map[string]string{
		"title": "Export invoices to CSV",
		"body":  "Monthly accounting export.",
	})
	if res.StatusCode != http.StatusCreated || created["slug"] != "export-invoices-to-csv" {
		t.Fatalf("create post: %d %+v", res.StatusCode, created)
	}

	// Cosmetic slug in /api/posts/{id} works.
	if res, got := do("GET", "/api/posts/1-anything-here", nil); res.StatusCode != 200 || got["title"] != "Export invoices to CSV" {
		t.Fatalf("get post: %d %+v", res.StatusCode, got)
	}
	if res, _ := do("POST", "/api/posts/1/comments", map[string]string{"body": "Plus one!"}); res.StatusCode != http.StatusCreated {
		t.Fatalf("create comment: %d", res.StatusCode)
	}

	// Member activity returns submitted and voted posts.
	if res, act := do("GET", "/api/me/activity", nil); res.StatusCode != 200 {
		t.Fatalf("activity: %d", res.StatusCode)
	} else {
		submitted := act["submitted"].([]any)
		voted := act["voted"].([]any)
		if len(submitted) != 1 || len(voted) != 1 {
			t.Fatalf("activity counts: submitted=%d voted=%d", len(submitted), len(voted))
		}
	}

	// Members can follow an idea and open/clear their in-app inbox.
	if res, f := do("POST", "/api/posts/1/follow", nil); res.StatusCode != http.StatusOK || f["following"] != true {
		t.Fatalf("follow post: %d %+v", res.StatusCode, f)
	}
	if res, p := do("GET", "/api/posts/1", nil); res.StatusCode != http.StatusOK || p["following"] != true {
		t.Fatalf("get followed post: %d %+v", res.StatusCode, p)
	}
	if res, page := do("GET", "/api/notifications", nil); res.StatusCode != http.StatusOK || page["unread"] != float64(0) {
		t.Fatalf("notifications: %d %+v", res.StatusCode, page)
	}
	if res, _ := do("POST", "/api/notifications/read", nil); res.StatusCode != http.StatusOK {
		t.Fatalf("mark notifications read: %d", res.StatusCode)
	}

	// The widget iframe cannot use the cookie; a popup mints a bearer token.
	_, tokBody := do("POST", "/api/auth/embed-token", map[string]any{})
	embedToken, _ := tokBody["token"].(string)
	if embedToken == "" {
		t.Fatalf("embed token missing: %+v", tokBody)
	}
	bearerMe := func(token string) map[string]any {
		t.Helper()
		req, _ := http.NewRequest("GET", ts.URL+"/api/me", nil)
		req.Header.Set("Authorization", "Bearer "+token)
		res, err := http.DefaultClient.Do(req) // no cookie jar
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		var out map[string]any
		_ = json.NewDecoder(res.Body).Decode(&out)
		return out
	}
	if got := bearerMe(embedToken); got["user"] == nil {
		t.Fatalf("bearer token did not sign in: %+v", got)
	}
	if got := bearerMe("not-a-token"); got["user"] != nil {
		t.Fatalf("bogus bearer token signed in: %+v", got)
	}

	// Member cannot access admin endpoint (403).
	if res, _ := do("PUT", "/api/posts/1/status", map[string]string{"status": "planned"}); res.StatusCode != http.StatusForbidden {
		t.Fatalf("non-admin set status: %d", res.StatusCode)
	}

	// Multipart upload without X-Requested-With is blocked by CSRF guard (415).
	upload := func(withHeader bool) (*http.Response, map[string]any) {
		var body bytes.Buffer
		mw := multipart.NewWriter(&body)
		fw, _ := mw.CreateFormFile("file", "shot.png")
		img := image.NewRGBA(image.Rect(0, 0, 10, 10))
		img.Set(0, 0, color.RGBA{R: 255, A: 255})
		_ = png.Encode(fw, img)
		_ = mw.Close()
		req, _ := http.NewRequest("POST", ts.URL+"/api/attachments", &body)
		req.Header.Set("Content-Type", mw.FormDataContentType())
		if withHeader {
			req.Header.Set("X-Requested-With", "fetch")
		}
		res, err := client.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		var out map[string]any
		_ = json.NewDecoder(res.Body).Decode(&out)
		return res, out
	}
	if res, _ := upload(false); res.StatusCode != http.StatusUnsupportedMediaType {
		t.Fatalf("upload without fetch header: %d", res.StatusCode)
	}
	res, att := upload(true)
	if res.StatusCode != http.StatusCreated {
		t.Fatalf("upload image: %d %+v", res.StatusCode, att)
	}
	attID := int64(att["id"].(float64))
	if res, created := do("POST", "/api/posts", map[string]any{
		"title":         "Receipt photo issue",
		"body":          "Looks blurry.",
		"attachmentIds": []int64{attID},
	}); res.StatusCode != http.StatusCreated {
		t.Fatalf("create post with attachment: %d %+v", res.StatusCode, created)
	}
	if res, _ := do("GET", att["url"].(string), nil); res.StatusCode != http.StatusOK || res.Header.Get("X-Content-Type-Options") != "nosniff" {
		t.Fatalf("get attachment: %d headers=%v", res.StatusCode, res.Header)
	}

	// Member cannot access admin settings or the triage queue (403).
	if res, _ := do("GET", "/api/admin/settings", nil); res.StatusCode != http.StatusForbidden {
		t.Fatalf("member admin settings: %d", res.StatusCode)
	}
	if res, _ := do("GET", "/api/admin/triage", nil); res.StatusCode != http.StatusForbidden {
		t.Fatalf("member triage: %d", res.StatusCode)
	}

	// Admin signs in, updates settings, manages categories, and checks /api/me site payload.
	if res, _ := do("POST", "/api/auth/magic-link", map[string]string{"email": "admin@acme.com"}); res.StatusCode != 200 {
		t.Fatalf("admin magic-link: %d", res.StatusCode)
	}
	completeSignIn(t, client, ts.URL, cm.last.Body)
	if res, tr := do("GET", "/api/admin/triage", nil); res.StatusCode != http.StatusOK {
		t.Fatalf("admin triage: %d %+v", res.StatusCode, tr)
	} else if bucket, ok := tr["needsReply"].(map[string]any); !ok {
		t.Fatalf("triage needs-reply bucket: %+v", tr)
	} else if needs, ok := bucket["count"].(float64); !ok || needs != 1 {
		t.Fatalf("triage needs-reply count: %+v", tr)
	}
	if res, stResp := do("PUT", "/api/admin/settings", map[string]any{
		"siteName":  "Acme Support",
		"heroTitle": "Tell us how we can improve",
	}); res.StatusCode != 200 || stResp["siteName"] != "Acme Support" {
		t.Fatalf("put admin settings: %d %+v", res.StatusCode, stResp)
	}
	if res, meResp := do("GET", "/api/me", nil); res.StatusCode != 200 || meResp["siteName"] != "Acme Support" {
		t.Fatalf("me after settings update: %d %+v", res.StatusCode, meResp)
	}
	if res, cat := do("POST", "/api/admin/categories", map[string]string{"name": "Delivery"}); res.StatusCode != http.StatusCreated || cat["slug"] != "delivery" {
		t.Fatalf("create category: %d %+v", res.StatusCode, cat)
	}

	// Status CRUD: add a named planned status, rename it, move a post into it,
	// filter by it, then delete it and remap the post to the default planned.
	if res, out := do("GET", "/api/statuses", nil); res.StatusCode != http.StatusOK {
		t.Fatalf("list statuses: %d", res.StatusCode)
	} else if list := out["statuses"].([]any); len(list) != 5 {
		t.Fatalf("default statuses: %+v", out)
	}
	res, createdStatus := do("POST", "/api/admin/statuses", map[string]string{"name": "Next quarter", "kind": "planned"})
	if res.StatusCode != http.StatusCreated || createdStatus["slug"] != "next-quarter" || createdStatus["kind"] != "planned" {
		t.Fatalf("create status: %d %+v", res.StatusCode, createdStatus)
	}
	if res, renamed := do("PATCH", "/api/admin/statuses/next-quarter", map[string]string{"name": "Q1 roadmap"}); res.StatusCode != http.StatusOK || renamed["name"] != "Q1 roadmap" {
		t.Fatalf("rename status: %d %+v", res.StatusCode, renamed)
	}
	if res, out := do("PUT", "/api/posts/1/status", map[string]any{
		"status": "next-quarter", "response": "On the Q1 roadmap.",
	}); res.StatusCode != http.StatusOK || out["status"] != "next-quarter" || out["statusName"] != "Q1 roadmap" || out["statusKind"] != "planned" {
		t.Fatalf("set custom status: %d %+v", res.StatusCode, out)
	}
	if res, out := do("GET", "/api/posts?status=next-quarter", nil); res.StatusCode != http.StatusOK {
		t.Fatalf("filter custom status: %d", res.StatusCode)
	} else if posts := out["posts"].([]any); len(posts) != 1 {
		t.Fatalf("custom status filter: %+v", out)
	}
	if res, out := do("GET", "/api/posts?statusKind=planned", nil); res.StatusCode != http.StatusOK {
		t.Fatalf("filter by stage: %d", res.StatusCode)
	} else if posts := out["posts"].([]any); len(posts) != 1 {
		t.Fatalf("stage filter: %+v", out)
	}
	if res, _ := do("DELETE", "/api/admin/statuses/next-quarter", map[string]string{}); res.StatusCode != http.StatusBadRequest {
		t.Fatalf("delete without move: %d", res.StatusCode)
	}
	if res, _ := do("DELETE", "/api/admin/statuses/next-quarter", map[string]string{"moveTo": "open"}); res.StatusCode != http.StatusBadRequest {
		t.Fatalf("move to another stage: %d", res.StatusCode)
	}
	if res, _ := do("DELETE", "/api/admin/statuses/next-quarter", map[string]string{"moveTo": "planned"}); res.StatusCode != http.StatusNoContent {
		t.Fatalf("delete status: %d", res.StatusCode)
	}
	if res, out := do("GET", "/api/posts/1", nil); res.StatusCode != http.StatusOK || out["status"] != "planned" || out["statusName"] != nil {
		t.Fatalf("post after status delete: %d %+v", res.StatusCode, out)
	}
	if res, _ := do("DELETE", "/api/admin/statuses/open", map[string]string{}); res.StatusCode != http.StatusConflict {
		t.Fatalf("delete last status of a stage: %d", res.StatusCode)
	}

	// CSV import previews and imports ideas without sending notifications.
	if res, out := do("POST", "/api/admin/import/preview", map[string]string{
		"ideas": "title,status,votes\n\"Imported idea\",planned,7\n",
	}); res.StatusCode != http.StatusOK || out["ideas"] != float64(1) {
		t.Fatalf("import preview: %d %+v", res.StatusCode, out)
	}
	if res, out := do("POST", "/api/admin/import", map[string]string{
		"ideas": "title,status,votes\n\"Imported idea\",planned,7\n",
	}); res.StatusCode != http.StatusOK || out["ideas"] != float64(1) {
		t.Fatalf("import: %d %+v", res.StatusCode, out)
	}
	if res, out := do("GET", "/api/posts?q=Imported", nil); res.StatusCode != http.StatusOK {
		t.Fatalf("imported post lookup: %d", res.StatusCode)
	} else if posts := out["posts"].([]any); len(posts) != 1 || posts[0].(map[string]any)["votes"] != float64(7) {
		t.Fatalf("imported post: %+v", out)
	}

	// Only shipped ideas can be published, and the changelog is a public list.
	if res, _ := do("PUT", "/api/posts/1/changelog", map[string]bool{"published": true}); res.StatusCode != http.StatusConflict {
		t.Fatalf("publish open idea: %d", res.StatusCode)
	}
	if res, out := do("PUT", "/api/posts/1/status", map[string]any{
		"status": "done", "response": "Shipped in v1.2.", "publishChangelog": true,
	}); res.StatusCode != http.StatusOK || out["changelogPublished"] != true {
		t.Fatalf("ship and publish post: %d %+v", res.StatusCode, out)
	}
	if res, ch := do("GET", "/api/changelog", nil); res.StatusCode != http.StatusOK {
		t.Fatalf("get changelog: %d", res.StatusCode)
	} else if posts := ch["posts"].([]any); len(posts) != 1 || posts[0].(map[string]any)["response"] != "Shipped in v1.2." {
		t.Fatalf("changelog payload: %+v", ch)
	}
	if res, _ := do("PUT", "/api/posts/1/changelog", map[string]bool{"published": false}); res.StatusCode != http.StatusOK {
		t.Fatalf("unpublish changelog: %d", res.StatusCode)
	}
	if res, ch := do("GET", "/api/changelog", nil); res.StatusCode != http.StatusOK {
		t.Fatalf("get empty changelog: %d", res.StatusCode)
	} else if posts := ch["posts"].([]any); len(posts) != 0 {
		t.Fatalf("unpublished changelog payload: %+v", ch)
	}

	// Widget script and /embed framing CSP headers.
	if res, _ := do("GET", "/widget.js", nil); res.StatusCode != http.StatusOK ||
		!strings.Contains(res.Header.Get("Content-Type"), "javascript") ||
		res.Header.Get("Cross-Origin-Resource-Policy") != "cross-origin" {
		t.Fatalf("widget.js: %d headers=%v", res.StatusCode, res.Header)
	}
	if res, _ := do("GET", "/embed", nil); res.StatusCode != http.StatusOK ||
		res.Header.Get("X-Frame-Options") != "DENY" ||
		!strings.Contains(res.Header.Get("Content-Security-Policy"), "frame-ancestors 'none'") {
		t.Fatalf("embed default headers: %v", res.Header)
	}
	if res, _ := do("PUT", "/api/admin/settings", map[string]any{
		"embedOrigins": "https://shop.example.com",
	}); res.StatusCode != http.StatusOK {
		t.Fatalf("set embed origins: %d", res.StatusCode)
	}
	if res, _ := do("GET", "/embed", nil); res.StatusCode != http.StatusOK ||
		res.Header.Get("X-Frame-Options") != "" ||
		!strings.Contains(res.Header.Get("Content-Security-Policy"), "frame-ancestors 'self' https://shop.example.com") {
		t.Fatalf("embed allowed origin headers: %v", res.Header)
	}

	// Merge endpoint (admin only) and private board read gate.
	if res, m := do("POST", "/api/posts/2/merge", map[string]int64{"targetId": 1}); res.StatusCode != http.StatusOK || m["mergedInto"] == nil {
		t.Fatalf("merge post: %d %+v", res.StatusCode, m)
	}
	if res, _ := do("PUT", "/api/admin/settings", map[string]any{"privateBoard": true}); res.StatusCode != http.StatusOK {
		t.Fatalf("enable private board: %d", res.StatusCode)
	}
	if res, _ := do("POST", "/api/auth/logout", nil); res.StatusCode != http.StatusOK {
		t.Fatalf("logout: %d", res.StatusCode)
	}
	if res, _ := do("GET", "/api/posts", nil); res.StatusCode != http.StatusUnauthorized {
		t.Fatalf("private board unauth /api/posts: %d", res.StatusCode)
	}
	if res, _ := do("GET", "/api/me", nil); res.StatusCode != http.StatusOK {
		t.Fatalf("private board /api/me must remain public: %d", res.StatusCode)
	}
}
