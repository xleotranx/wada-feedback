package httpapi_test

import (
	"bytes"
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"testing"

	"wada-feedback/internal/httpapi"
	"wada-feedback/internal/mail"
	"wada-feedback/internal/service"
	"wada-feedback/internal/store"
)

type adminQCMail struct{ last mail.Message }

func (m *adminQCMail) Send(_ context.Context, msg mail.Message) error { m.last = msg; return nil }

// Every admin endpoint must reject visitors and members before the handler
// touches a post, status, category, or setting.
func TestAdminRoutesRequireAdmin(t *testing.T) {
	st, err := store.Open(context.Background(), ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	fm := &adminQCMail{}
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	svc := service.New(st, fm, service.Options{
		BaseURL: "http://example.test", SiteName: "Acme", AdminEmail: "boss@acme.com",
		SessionSecret: "test-secret-0123456789abcdef0123456789abcdef",
		UploadsDir:    t.TempDir(),
	}, log)
	ts := httptest.NewServer(httpapi.NewRouter(httpapi.Options{Service: svc, DB: st.DB, Log: log}))
	defer ts.Close()

	type route struct{ method, path, body string }
	routes := []route{
		{"PUT", "/api/posts/1/status", `{"status":"done","response":"x"}`},
		{"PUT", "/api/posts/1/changelog", `{"published":true}`},
		{"GET", "/api/posts/1/events", ""},
		{"POST", "/api/posts/1/merge", `{"targetId":2}`},
		{"GET", "/api/admin/triage", ""},
		{"GET", "/api/admin/triage?bucket=new", ""},
		{"GET", "/api/admin/settings", ""},
		{"PUT", "/api/admin/settings", `{"siteName":"X"}`},
		{"POST", "/api/admin/webhook/test", ""},
		{"POST", "/api/admin/categories", `{"name":"X"}`},
		{"PATCH", "/api/admin/categories/1", `{"name":"X"}`},
		{"DELETE", "/api/admin/categories/1", `{}`},
		{"POST", "/api/admin/statuses", `{"name":"X","kind":"open"}`},
		{"PATCH", "/api/admin/statuses/open", `{"name":"X"}`},
		{"DELETE", "/api/admin/statuses/open", `{"moveTo":"planned"}`},
		{"POST", "/api/admin/import/preview", `{"ideas":"title\nx"}`},
		{"POST", "/api/admin/import", `{"ideas":"title\nx"}`},
		{"GET", "/api/admin/users", ""},
		{"PATCH", "/api/admin/users/1/role", `{"isAdmin":true}`},
	}
	jar, _ := cookiejar.New(nil)
	client := &http.Client{Jar: jar, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	do := func(method, path, body string) int {
		t.Helper()
		req, err := http.NewRequest(method, ts.URL+path, bytes.NewBufferString(body))
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Content-Type", "application/json")
		res, err := client.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		io.Copy(io.Discard, res.Body)
		res.Body.Close()
		return res.StatusCode
	}

	for _, r := range routes {
		if code := do(r.method, r.path, r.body); code != http.StatusUnauthorized {
			t.Errorf("%s %s as visitor = %d, want 401", r.method, r.path, code)
		}
	}

	// Sign in as a regular member, then every route must be forbidden.
	if code := do("POST", "/api/auth/magic-link", `{"email":"member@example.com"}`); code != http.StatusOK {
		t.Fatalf("magic-link = %d", code)
	}
	completeSignIn(t, client, ts.URL, fm.last.Body)
	for _, r := range routes {
		if code := do(r.method, r.path, r.body); code != http.StatusForbidden {
			t.Errorf("%s %s as member = %d, want 403", r.method, r.path, code)
		}
	}
}
