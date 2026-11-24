package httpapi_test

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"regexp"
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

var verifyRe = regexp.MustCompile(`/api/auth/verify\?\S+`)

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

	// Visitor cannot create a post or read member activity (401).
	if res, _ := do("POST", "/api/posts", map[string]string{"title": "Export to CSV"}); res.StatusCode != 401 {
		t.Fatalf("unauth create: %d", res.StatusCode)
	}
	if res, _ := do("GET", "/api/me/activity", nil); res.StatusCode != 401 {
		t.Fatalf("unauth activity: %d", res.StatusCode)
	}

	// Sign in via magic link.
	if res, _ := do("POST", "/api/auth/magic-link", map[string]string{"email": "lan@example.com", "redirect": "/new"}); res.StatusCode != 200 {
		t.Fatalf("magic-link: %d", res.StatusCode)
	}
	verifyPath := verifyRe.FindString(cm.last.Body)
	if verifyPath == "" {
		t.Fatalf("no verify path in %q", cm.last.Body)
	}
	res, _ := do("GET", verifyPath, nil)
	if res.StatusCode != http.StatusSeeOther || res.Header.Get("Location") != "/welcome?redirect="+url.QueryEscape("/new") {
		t.Fatalf("verify redirect: %d %s", res.StatusCode, res.Header.Get("Location"))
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

	// Member cannot access admin endpoint (403).
	if res, _ := do("PUT", "/api/posts/1/status", map[string]string{"status": "planned"}); res.StatusCode != http.StatusForbidden {
		t.Fatalf("non-admin set status: %d", res.StatusCode)
	}
}
