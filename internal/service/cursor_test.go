package service

import (
	"errors"
	"strings"
	"testing"
)

func TestSeenCursorRoundTrip(t *testing.T) {
	for _, ids := range [][]int64{
		{1},
		{1, 2, 3, 100, 101},
		{42, 7, 7, 9000000},
	} {
		encoded, err := encodeSeenCursor(ids)
		if err != nil {
			t.Fatalf("encode %v: %v", ids, err)
		}
		decoded, ok, err := decodeSeenCursor(encoded)
		if err != nil || !ok {
			t.Fatalf("decode %q: ok=%v err=%v", encoded, ok, err)
		}
		seen := map[int64]bool{}
		for _, id := range decoded {
			seen[id] = true
		}
		for _, id := range ids {
			if !seen[id] {
				t.Fatalf("round trip lost %d: %v -> %q -> %v", id, ids, encoded, decoded)
			}
		}
	}
}

func TestSeenCursorRejectsGarbage(t *testing.T) {
	for _, raw := range []string{
		"garbage",
		seenCursorPrefix,
		seenCursorPrefix + "!!!!",
		seenCursorPrefix + "eJw=",
	} {
		if _, ok, err := decodeSeenCursor(raw); ok && err == nil {
			t.Fatalf("accepted %q", raw)
		}
	}
	if _, ok, err := decodeSeenCursor("12:34"); ok || err != nil {
		t.Fatalf("legacy cursor should be left to the old parser: ok=%v err=%v", ok, err)
	}
	if !strings.HasPrefix(seenCursorPrefix, "v") {
		t.Fatal("cursor prefix should be versioned")
	}
}

func TestSeenCursorStaysBounded(t *testing.T) {
	ids := make([]int64, maxSeenCursorIDs+1)
	for i := range ids {
		ids[i] = int64(i + 1)
	}
	if _, err := encodeSeenCursor(ids); !errors.Is(err, errBadCursor) {
		t.Fatalf("oversized cursor: %v", err)
	}
}
