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
	"testing"
	"testing/fstest"

	"wada-feedback/internal/httpapi"
	"wada-feedback/internal/service"
	"wada-feedback/internal/store"
)

func TestAPITokens(t *testing.T) {
	st, err := store.Open(context.Background(), ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	cm := &captureMail{}
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	svc := service.New(st, cm, service.Options{
		BaseURL: "http://example.test", SiteName: "Acme", AdminEmail: "admin@acme.com",
		SessionSecret: "test-secret-0123456789abcdef0123456789abcdef", UploadsDir: t.TempDir(),
	}, log)
	ts := httptest.NewServer(httpapi.NewRouter(httpapi.Options{
		Service: svc, DB: st.DB, Log: log, Static: fstest.MapFS{"index.html": {Data: []byte("<!doctype html>")}},
	}))
	defer ts.Close()

	jar, _ := cookiejar.New(nil)
	browser := &http.Client{Jar: jar}
	plain := &http.Client{}
	call := func(c *http.Client, method, path, bearer string, body any) (int, map[string]any) {
		t.Helper()
		var rdr io.Reader
		if body != nil {
			b, _ := json.Marshal(body)
			rdr = bytes.NewReader(b)
		}
		req, _ := http.NewRequest(method, ts.URL+path, rdr)
		req.Header.Set("Content-Type", "application/json")
		if bearer != "" {
			req.Header.Set("Authorization", "Bearer "+bearer)
		}
		res, err := c.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		var out map[string]any
		_ = json.NewDecoder(res.Body).Decode(&out)
		return res.StatusCode, out
	}

	// Sign the admin in through the browser flow.
	if code, _ := call(browser, "POST", "/api/auth/magic-link", "", map[string]string{"email": "admin@acme.com"}); code != 200 {
		t.Fatalf("magic link: %d", code)
	}
	completeSignIn(t, browser, ts.URL, cm.last.Body)

	code, created := call(browser, "POST", "/api/admin/api-tokens", "", map[string]string{"name": "Zapier", "scope": "write"})
	if code != http.StatusCreated {
		t.Fatalf("create: %d %v", code, created)
	}
	writeTok, _ := created["token"].(string)
	_, created = call(browser, "POST", "/api/admin/api-tokens", "", map[string]string{"name": "Dashboard", "scope": "read"})
	readTok, _ := created["token"].(string)
	readID := int64(created["id"].(float64))

	// Read token: can read, cannot write.
	if code, me := call(plain, "GET", "/api/me", readTok, nil); code != 200 || me["user"] == nil {
		t.Fatalf("read me: %d %v", code, me)
	}
	// Tokens cannot reach admin endpoints that expose PII, settings or exports.
	for _, path := range []string{
		"/api/admin/users", "/api/admin/settings", "/api/admin/export?kind=ideas", "/api/admin/deliveries",
	} {
		if code, body := call(plain, "GET", path, readTok, nil); code != http.StatusForbidden {
			t.Fatalf("read token reached %s: %d %v", path, code, body)
		}
		if code, _ := call(plain, "GET", path, writeTok, nil); code != http.StatusForbidden {
			t.Fatalf("write token reached %s: %d", path, code)
		}
	}
	if code, _ := call(plain, "GET", "/api/admin/insights", readTok, nil); code != http.StatusOK {
		t.Fatalf("read token lost insights: %d", code)
	}
	if code, _ := call(plain, "POST", "/api/posts", readTok, map[string]string{"title": "From a script"}); code != http.StatusForbidden {
		t.Fatalf("read token wrote: %d", code)
	}
	// Write token: can create ideas; cannot manage tokens or sign-in.
	if code, p := call(plain, "POST", "/api/posts", writeTok, map[string]string{"title": "From a script"}); code != http.StatusCreated && code != 200 {
		t.Fatalf("write token create post: %d %v", code, p)
	}
	if code, page := call(browser, "GET", "/api/posts/1/events", "", nil); code != 200 || page["events"] == nil || page["hasMore"] != false {
		t.Fatalf("admin timeline: %d %v", code, page)
	} else if events, _ := page["events"].([]any); len(events) != 1 {
		t.Fatalf("admin timeline events: %v", page)
	}
	if code, _ := call(browser, "GET", "/api/posts/999999/events", "", nil); code != http.StatusNotFound {
		t.Fatalf("missing timeline post: %d", code)
	}
	if code, _ := call(plain, "POST", "/api/admin/api-tokens", writeTok, map[string]string{"name": "x", "scope": "write"}); code != http.StatusForbidden {
		t.Fatalf("token minted a token: %d", code)
	}
	if code, _ := call(plain, "POST", "/api/auth/logout-all", writeTok, nil); code != http.StatusForbidden {
		t.Fatalf("token reached auth: %d", code)
	}
	// Unknown and revoked tokens are rejected, not treated as anonymous.
	if code, _ := call(plain, "GET", "/api/me", "wfk_nope", nil); code != http.StatusUnauthorized {
		t.Fatalf("bad token: %d", code)
	}
	if code, _ := call(browser, "DELETE", "/api/admin/api-tokens/"+itoa(readID), "", nil); code != http.StatusNoContent {
		t.Fatalf("revoke: %d", code)
	}
	if code, _ := call(plain, "GET", "/api/me", readTok, nil); code != http.StatusUnauthorized {
		t.Fatalf("revoked token still works: %d", code)
	}
	code, list := call(browser, "GET", "/api/admin/api-tokens", "", nil)
	tokens, _ := list["tokens"].([]any)
	if code != 200 || len(tokens) != 1 {
		t.Fatalf("list: %d %v", code, list)
	}
	if first := tokens[0].(map[string]any); first["token"] != nil || first["lastUsedAt"] == nil {
		t.Fatalf("list leaks the secret or misses last use: %v", first)
	}
}

func itoa(n int64) string { b, _ := json.Marshal(n); return string(b) }
