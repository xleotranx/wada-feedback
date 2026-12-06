package service

import "testing"

func TestSafeRedirectRejectsControlAndBackslash(t *testing.T) {
	for _, p := range []string{
		"/\t/evil.com",
		"/\n/evil.com",
		"/\r/evil.com",
		"/\x7f/evil.com",
		"/\\evil.com",
		"/p/1\t",
	} {
		if got := SafeRedirect(p); got != "/" {
			t.Errorf("SafeRedirect(%q) = %q, want /", p, got)
		}
	}
	for _, p := range []string{"/p/42", "/roadmap?sort=new", "/?q=1"} {
		if got := SafeRedirect(p); got != p {
			t.Errorf("SafeRedirect(%q) = %q, want unchanged", p, got)
		}
	}
}
