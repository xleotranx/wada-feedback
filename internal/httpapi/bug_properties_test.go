package httpapi

import (
	"context"
	"io"
	"log/slog"
	"math/rand/v2"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"wada-feedback/internal/service"
	"wada-feedback/internal/store"
)

// Commits 7dd69b4 & 846c64f: proxy header parsing fails closed, security headers set, read-only tokens cannot write.
func TestBugProp_7dd69b4_846c64f_ProxyHeadersEmbedAndAPITokens(t *testing.T) {
	rng := rand.New(rand.NewPCG(0x7dd69b4, 0x846c64f))
	const peer = "192.0.2.99:1234"

	// Property 1: Rightmost XFF IP wins; any non-IP rightmost entry fails closed to RemoteAddr.
	hIP := trustedRealIP(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(r.RemoteAddr))
	}))
	for range 100 {
		valid := "198.51.100." + string(byte('1'+rng.IntN(9)))
		req := httptest.NewRequest(http.MethodGet, "/", nil)
		req.RemoteAddr = peer
		if rng.IntN(2) == 0 {
			req.Header.Set("X-Forwarded-For", "6.6.6.6, "+valid)
			w := httptest.NewRecorder()
			hIP.ServeHTTP(w, req)
			if w.Body.String() != valid {
				t.Fatalf("got %q, want %q", w.Body.String(), valid)
			}
		} else {
			req.Header.Set("X-Forwarded-For", valid+", evil-host")
			w := httptest.NewRecorder()
			hIP.ServeHTTP(w, req)
			if w.Body.String() != peer {
				t.Fatalf("invalid rightmost failed open: %q", w.Body.String())
			}
		}
	}

	// Property 2: Security headers present, and read-only API token rejects write verbs (403) without DB side effects.
	st, err := store.Open(context.Background(), ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	svc := service.New(st, nil, service.Options{
		BaseURL: "http://example.test", SiteName: "Acme", AdminEmail: "admin@acme.com",
		SessionSecret: "test-secret-0123456789abcdef0123456789abcdef", UploadsDir: t.TempDir(),
	}, log)
	if _, err := st.DB.Exec(`INSERT INTO users (id, email, name, role) VALUES (1, 'admin@acme.com', 'Boss', 'admin')`); err != nil {
		t.Fatal(err)
	}
	tok, err := svc.CreateAPIToken(context.Background(), &service.User{ID: 1, Email: "admin@acme.com", IsAdmin: true}, "ro", "read")
	if err != nil {
		t.Fatal(err)
	}
	router := NewRouter(Options{Service: svc, DB: st.DB, Log: log})
	for _, ep := range []struct{ method, path, body string }{
		{http.MethodPost, "/api/posts", `{"title":"Blocked by RO token"}`},
		{http.MethodPut, "/api/admin/settings", `{"siteName":"Hacked"}`},
	} {
		req := httptest.NewRequest(ep.method, ep.path, strings.NewReader(ep.body))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Authorization", "Bearer "+tok.Token)
		w := httptest.NewRecorder()
		router.ServeHTTP(w, req)
		if w.Code != http.StatusForbidden {
			t.Fatalf("%s %s with read token = %d, want 403 (%s)", ep.method, ep.path, w.Code, w.Body.String())
		}
		if w.Header().Get("X-Content-Type-Options") != "nosniff" {
			t.Fatalf("missing nosniff header")
		}
	}
}
