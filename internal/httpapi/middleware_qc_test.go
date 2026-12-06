package httpapi

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestTrustedRealIP(t *testing.T) {
	const peer = "192.0.2.10:4321"
	cases := []struct {
		name    string
		headers map[string][]string
		want    string
	}{
		{"no forwarded headers keeps peer", nil, peer},
		{"rightmost xff wins", map[string][]string{
			"X-Forwarded-For": {"203.0.113.9, 198.51.100.4"},
		}, "198.51.100.4"},
		{"spoofed true-client-ip ignored", map[string][]string{
			"True-Client-IP": {"6.6.6.6"},
		}, peer},
		{"x-real-ip fallback", map[string][]string{
			"X-Real-IP": {"198.51.100.7"},
		}, "198.51.100.7"},
		{"invalid rightmost fails closed", map[string][]string{
			"X-Forwarded-For": {"198.51.100.7, not-an-ip"},
		}, peer},
		{"multiple xff header lines use last", map[string][]string{
			"X-Forwarded-For": {"6.6.6.6, 198.51.100.1", "203.0.113.5"},
		}, "203.0.113.5"},
		{"invalid x-real-ip ignored", map[string][]string{
			"X-Real-IP": {"not-an-ip"},
		}, peer},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var got string
			h := trustedRealIP(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				got = r.RemoteAddr
			}))
			req := httptest.NewRequest(http.MethodGet, "/", nil)
			req.RemoteAddr = peer
			for k, vs := range tc.headers {
				for _, v := range vs {
					req.Header.Add(k, v)
				}
			}
			h.ServeHTTP(httptest.NewRecorder(), req)
			if got != tc.want {
				t.Fatalf("RemoteAddr = %q, want %q", got, tc.want)
			}
		})
	}
}
