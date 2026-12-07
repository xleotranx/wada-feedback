package httpapi

import (
	"strings"
	"testing"

	"wada-feedback/internal/service"
)

func TestInjectMetaEscapesAndReplacesTitle(t *testing.T) {
	index := []byte(`<html><head><meta charset="UTF-8" /><title>Feedback</title></head><body></body></html>`)
	out := string(injectMeta(index, service.PageMeta{
		Title: `"><script>alert(1)</script>`, Description: "a & b", URL: "https://f.example/p/1", Type: "article",
	}))
	if strings.Contains(out, "<script>alert") || strings.Contains(out, "<title>Feedback</title>") {
		t.Fatalf("unsafe or stale output: %s", out)
	}
	for _, want := range []string{
		`<title>&#34;&gt;&lt;script&gt;alert(1)&lt;/script&gt;</title>`,
		`<meta name="description" content="a &amp; b" />`,
		`<meta property="og:type" content="article" />`,
		`<link rel="canonical" href="https://f.example/p/1" />`,
	} {
		if !strings.Contains(out, want) {
			t.Fatalf("missing %s in %s", want, out)
		}
	}
	if strings.Count(out, "<title>") != 1 {
		t.Fatal("exactly one title")
	}
}
