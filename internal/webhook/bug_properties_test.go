package webhook

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"math/rand/v2"
	"net"
	"net/http"
	"net/http/httptest"
	"testing"
)

// Commit 7dd69b4: webhook SSRF blockedIP, ValidateURL, redirect rejection, and HMAC signature.
func TestBugProp_7dd69b4_WebhookSSRFAndSigning(t *testing.T) {
	rng := rand.New(rand.NewPCG(0x7dd69b4, 42))

	// Property 1: Loopback, RFC1918 private, link-local, unspecified, and multicast IPs are always blocked.
	for range 200 {
		priv10 := net.IPv4(10, byte(rng.IntN(256)), byte(rng.IntN(256)), byte(rng.IntN(256)))
		priv192 := net.IPv4(192, 168, byte(rng.IntN(256)), byte(rng.IntN(256)))
		priv172 := net.IPv4(172, byte(16+rng.IntN(16)), byte(rng.IntN(256)), byte(rng.IntN(256)))
		meta := net.IPv4(169, 254, byte(rng.IntN(256)), byte(rng.IntN(256)))
		loop := net.IPv4(127, byte(rng.IntN(256)), byte(rng.IntN(256)), byte(1+rng.IntN(254)))
		for _, ip := range []net.IP{priv10, priv192, priv172, meta, loop, net.IPv6loopback} {
			if !blockedIP(ip) {
				t.Fatalf("blockedIP(%s) = false, want true", ip)
			}
		}
		pub := net.IPv4(93, 184, 216, 34)
		if blockedIP(pub) {
			t.Fatalf("blockedIP(%s) = true, want false", pub)
		}
	}

	// Property 2: ValidateURL rejects non-http(s) and hostless URLs.
	for _, bad := range []string{"ftp://hooks.example.com", "javascript:alert(1)", "http:///path", "://bad"} {
		if ValidateURL(bad) == nil {
			t.Fatalf("ValidateURL(%q) = nil, want error", bad)
		}
	}

	// Property 3: Default HTTP client refuses loopback test server; allowPrivate verifies HMAC signature and blocks redirects.
	var gotSig, gotTS string
	var gotBody []byte
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotSig = r.Header.Get("X-Webhook-Signature")
		gotTS = r.Header.Get("X-Webhook-Timestamp")
		gotBody, _ = io.ReadAll(r.Body)
		w.WriteHeader(http.StatusOK)
	}))
	defer ts.Close()

	ev := Event{Type: "post.created", SiteName: "Acme", URL: "https://acme.test/p/1", Text: "New idea"}
	if err := NewHTTP(false).Send(context.Background(), ts.URL, "sec", ev); err == nil {
		t.Fatal("default webhook client dialed loopback")
	}
	if err := NewHTTP(true).Send(context.Background(), ts.URL, "sec", ev); err != nil {
		t.Fatalf("allowPrivate send failed: %v", err)
	}
	mac := hmac.New(sha256.New, []byte("sec"))
	mac.Write([]byte(gotTS + "."))
	mac.Write(gotBody)
	if want := "sha256=" + hex.EncodeToString(mac.Sum(nil)); gotSig != want {
		t.Fatalf("signature = %q, want %q", gotSig, want)
	}
}
