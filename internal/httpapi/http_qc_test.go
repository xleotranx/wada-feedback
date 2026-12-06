package httpapi_test

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"

	"wada-feedback/internal/httpapi"
	"wada-feedback/internal/mail"
	"wada-feedback/internal/service"
	"wada-feedback/internal/store"
)

type qcMail struct{}

func (qcMail) Send(context.Context, mail.Message) error { return nil }

func newQCServer(t *testing.T, rateLimit, trustProxy bool) (*httptest.Server, func()) {
	t.Helper()
	st, err := store.Open(context.Background(), ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	svc := service.New(st, qcMail{}, service.Options{
		BaseURL: "http://example.test", SiteName: "Acme",
		SessionSecret: "test-secret-0123456789abcdef0123456789abcdef",
		UploadsDir:    t.TempDir(),
	}, log)
	static := fstest.MapFS{"index.html": {Data: []byte("<!doctype html><title>SPA</title>")}}
	r := httpapi.NewRouter(httpapi.Options{
		Service: svc, DB: st.DB, Log: log, Static: static,
		RateLimit: rateLimit, TrustProxy: trustProxy,
	})
	return httptest.NewServer(r), func() { st.Close() }
}

func TestHEADHealthAndWidget(t *testing.T) {
	ts, closeStore := newQCServer(t, false, false)
	defer closeStore()
	defer ts.Close()

	res, err := http.Head(ts.URL + "/healthz")
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(res.Body)
	res.Body.Close()
	if res.StatusCode != http.StatusOK {
		t.Fatalf("HEAD /healthz: %d", res.StatusCode)
	}
	if ct := res.Header.Get("Content-Type"); !strings.Contains(ct, "application/json") {
		t.Fatalf("HEAD /healthz fell through to the SPA: Content-Type=%q", ct)
	}
	if cc := res.Header.Get("Cache-Control"); cc != "no-store" {
		t.Fatalf("HEAD /healthz Cache-Control=%q, want no-store", cc)
	}
	if len(body) != 0 {
		t.Fatalf("HEAD /healthz returned a body: %q", body)
	}

	res, err = http.Head(ts.URL + "/widget.js")
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if res.StatusCode != http.StatusOK {
		t.Fatalf("HEAD /widget.js: %d", res.StatusCode)
	}
	if ct := res.Header.Get("Content-Type"); !strings.Contains(ct, "javascript") {
		t.Fatalf("HEAD /widget.js Content-Type=%q", ct)
	}
	if res.Header.Get("Cross-Origin-Resource-Policy") != "cross-origin" {
		t.Fatalf("HEAD /widget.js CORP=%q", res.Header.Get("Cross-Origin-Resource-Policy"))
	}
}

func TestWidgetScriptResizesEmbeddedFrame(t *testing.T) {
	ts, closeStore := newQCServer(t, false, false)
	defer closeStore()
	defer ts.Close()

	res, err := http.Get(ts.URL + "/widget.js")
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(res.Body)
	res.Body.Close()
	script := string(body)
	for _, want := range []string{"wada-feedback:height", "e.source !== frame.contentWindow", "e.origin !== origin"} {
		if !strings.Contains(script, want) {
			t.Fatalf("widget.js is missing %q", want)
		}
	}
}

func TestSPARejectsOtherMethodsWithAllow(t *testing.T) {
	ts, closeStore := newQCServer(t, false, false)
	defer closeStore()
	defer ts.Close()

	req, err := http.NewRequest(http.MethodPost, ts.URL+"/p/1", strings.NewReader("x"))
	if err != nil {
		t.Fatal(err)
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if res.StatusCode != http.StatusMethodNotAllowed {
		t.Fatalf("POST SPA route: %d", res.StatusCode)
	}
	if allow := res.Header.Get("Allow"); allow != "GET, HEAD" {
		t.Fatalf("POST SPA route Allow=%q, want GET, HEAD", allow)
	}
}

// A proxy appends the real client IP to X-Forwarded-For. The leftmost entries
// are client-controlled, so they must not pick the rate-limit bucket.
func TestTrustProxyRateLimitUsesRightmostForwardedIP(t *testing.T) {
	ts, closeStore := newQCServer(t, true, true)
	defer closeStore()
	defer ts.Close()

	post := func(leftmost, rightmost string) int {
		t.Helper()
		req, err := http.NewRequest(http.MethodPost, ts.URL+"/api/auth/magic-link",
			strings.NewReader(`{"email":"qc@example.com"}`))
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-Forwarded-For", leftmost+", "+rightmost)
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		io.Copy(io.Discard, res.Body)
		res.Body.Close()
		return res.StatusCode
	}

	for i := 0; i < 5; i++ {
		if code := post(fmt.Sprintf("10.0.0.%d", i+1), "203.0.113.7"); code != http.StatusOK {
			t.Fatalf("magic-link request %d: %d", i+1, code)
		}
	}
	if code := post("10.0.0.99", "203.0.113.7"); code != http.StatusTooManyRequests {
		t.Fatalf("rotating the spoofed XFF prefix bypassed the limiter: got %d, want 429", code)
	}
	if code := post("10.0.0.1", "203.0.113.8"); code != http.StatusOK {
		t.Fatalf("a different forwarded client shares the limited bucket: got %d, want 200", code)
	}
}
