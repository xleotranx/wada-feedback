package service

import (
	"math/rand"
	"strings"
	"testing"
	"unicode"
)

func randomHelperText(rng *rand.Rand, n int) string {
	const pool = "abcXYZ019 \t\n\r-_.!@#/\\\u00e9\u4e16\u754c\u200b\u0000"
	var b strings.Builder
	for range n {
		b.WriteRune(rune(pool[rng.Intn(len(pool))]))
	}
	return b.String()
}

// cleanText is the boundary for every free-text field. It must be idempotent,
// trim the edges, and leave only printable runes plus newline and tab.
func TestPropertyCleanText(t *testing.T) {
	rng := rand.New(rand.NewSource(42))
	for i := 0; i < 1000; i++ {
		s := randomHelperText(rng, rng.Intn(80))
		cleaned := cleanText(s)
		if again := cleanText(cleaned); again != cleaned {
			t.Fatalf("cleanText not idempotent: %q -> %q -> %q", s, cleaned, again)
		}
		for _, r := range cleaned {
			if r != '\n' && r != '\t' && unicode.IsControl(r) {
				t.Fatalf("cleanText left control %q in %q", r, cleaned)
			}
		}
		if strings.TrimSpace(cleaned) != cleaned {
			t.Fatalf("cleanText left edge whitespace: %q", cleaned)
		}

		line := cleanLine(s)
		if again := cleanLine(line); again != line {
			t.Fatalf("cleanLine not idempotent: %q -> %q -> %q", s, line, again)
		}
		if strings.ContainsAny(line, "\n\t\r") || strings.Contains(line, "  ") {
			t.Fatalf("cleanLine did not collapse whitespace: %q", line)
		}
	}
}

// Slug is cosmetic, so the proof obligation is narrow: lowercase ASCII
// alphanumerics and single dashes, never empty edges, never over 60 bytes.
func TestPropertySlug(t *testing.T) {
	rng := rand.New(rand.NewSource(7))
	for i := 0; i < 1000; i++ {
		s := randomHelperText(rng, rng.Intn(120))
		slug := Slug(s)
		if len(slug) > 60 || strings.Trim(slug, "-") != slug || strings.Contains(slug, "--") {
			t.Fatalf("bad slug %q from %q", slug, s)
		}
		for _, r := range slug {
			if !(r >= 'a' && r <= 'z') && !(r >= '0' && r <= '9') && r != '-' {
				t.Fatalf("bad slug rune %q in %q", r, slug)
			}
		}
		if again := Slug(slug); again != slug {
			t.Fatalf("slug not idempotent: %q -> %q", slug, again)
		}
	}
}

// SafeRedirect must only ever return a same-site path, and re-sanitizing it
// must change nothing.
func TestPropertySafeRedirect(t *testing.T) {
	rng := rand.New(rand.NewSource(9))
	for i := 0; i < 1000; i++ {
		s := randomHelperText(rng, rng.Intn(80))
		redirect := SafeRedirect(s)
		if redirect != "/" {
			if !strings.HasPrefix(redirect, "/") || strings.HasPrefix(redirect, "//") ||
				strings.HasPrefix(redirect, "/\\") || strings.HasPrefix(redirect, "/api/") {
				t.Fatalf("unsafe redirect %q from %q", redirect, s)
			}
		}
		if again := SafeRedirect(redirect); again != redirect {
			t.Fatalf("SafeRedirect not idempotent: %q -> %q", redirect, again)
		}
	}
}

// Attachment ids are deduped before use; the result must keep only positive
// ids, in first-seen order, with no duplicates.
func TestPropertyDedupeIDs(t *testing.T) {
	rng := rand.New(rand.NewSource(11))
	for i := 0; i < 1000; i++ {
		ids := make([]int64, rng.Intn(20))
		for j := range ids {
			ids[j] = int64(rng.Intn(12) - 3)
		}
		out := dedupeIDs(ids)
		seen := map[int64]bool{}
		next := 0
		for _, id := range out {
			if id <= 0 {
				t.Fatalf("non-positive id %d survived in %v -> %v", id, ids, out)
			}
			if seen[id] {
				t.Fatalf("duplicate id %d survived in %v -> %v", id, ids, out)
			}
			seen[id] = true
			for next < len(ids) && ids[next] != id {
				next++
			}
			if next == len(ids) {
				t.Fatalf("id %d is not in first-seen order: %v -> %v", id, ids, out)
			}
			next++
		}
		if again := dedupeIDs(out); len(again) != len(out) {
			t.Fatalf("dedupeIDs not idempotent: %v -> %v -> %v", ids, out, again)
		}
	}
}
