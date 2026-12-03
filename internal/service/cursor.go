package service

import (
	"bytes"
	"compress/zlib"
	"encoding/base64"
	"encoding/binary"
	"errors"
	"io"
	"math"
	"slices"
	"strings"
)

// Top-sort paging carries the ids already shown. The next page is the current
// top page among the *unseen* posts: a row cannot repeat, and a row that moves
// up or down between requests is still considered. The set is sorted, delta
// varint encoded, and base64url encoded; only large sets are compressed, so a
// normal first page does not allocate a compression window.
const (
	seenCursorPrefix = "v2."
	// Stay below SQLite's default 32766 bound parameters; the cursor is also
	// bounded before it can grow into a URL that proxies reject.
	maxSeenCursorIDs     = 30000
	maxSeenCursorRaw     = maxSeenCursorIDs * binary.MaxVarintLen64
	cursorRaw            = byte(0)
	cursorCompressed     = byte(1)
	cursorCompressAtSize = 1024
)

var errBadCursor = errors.New("invalid page cursor")

func encodeSeenCursor(ids []int64) (string, error) {
	sorted := slices.Clone(ids)
	slices.Sort(sorted)
	if len(sorted) > maxSeenCursorIDs {
		return "", errBadCursor
	}

	var raw []byte
	var prev uint64
	for _, id := range sorted {
		if id <= 0 {
			return "", errBadCursor
		}
		next := uint64(id)
		if next == prev {
			continue
		}
		var buf [binary.MaxVarintLen64]byte
		n := binary.PutUvarint(buf[:], next-prev)
		raw = append(raw, buf[:n]...)
		prev = next
	}

	payload := make([]byte, 0, len(raw)+1)
	if len(raw) >= cursorCompressAtSize {
		var compressed bytes.Buffer
		zw := zlib.NewWriter(&compressed)
		if _, err := zw.Write(raw); err != nil {
			return "", err
		}
		if err := zw.Close(); err != nil {
			return "", err
		}
		payload = append(payload, cursorCompressed)
		payload = append(payload, compressed.Bytes()...)
	} else {
		payload = append(payload, cursorRaw)
		payload = append(payload, raw...)
	}
	return seenCursorPrefix + base64.RawURLEncoding.EncodeToString(payload), nil
}

// decodeSeenCursor returns ok=false when the string is not a v2 cursor, so the
// caller can still parse cursors issued before this format existed.
func decodeSeenCursor(s string) (ids []int64, ok bool, err error) {
	if !strings.HasPrefix(s, seenCursorPrefix) {
		return nil, false, nil
	}
	data, err := base64.RawURLEncoding.DecodeString(strings.TrimPrefix(s, seenCursorPrefix))
	if err != nil || len(data) == 0 {
		return nil, true, errBadCursor
	}
	var raw []byte
	switch data[0] {
	case cursorRaw:
		raw = data[1:]
		if len(raw) > maxSeenCursorRaw {
			return nil, true, errBadCursor
		}
	case cursorCompressed:
		zr, err := zlib.NewReader(bytes.NewReader(data[1:]))
		if err != nil {
			return nil, true, errBadCursor
		}
		defer zr.Close()
		raw, err = io.ReadAll(io.LimitReader(zr, maxSeenCursorRaw+1))
		if err != nil || len(raw) > maxSeenCursorRaw {
			return nil, true, errBadCursor
		}
	default:
		return nil, true, errBadCursor
	}

	var prev uint64
	for len(raw) > 0 {
		delta, n := binary.Uvarint(raw)
		if n <= 0 || delta == 0 || delta > math.MaxInt64-prev {
			return nil, true, errBadCursor
		}
		prev += delta
		ids = append(ids, int64(prev))
		if len(ids) > maxSeenCursorIDs {
			return nil, true, errBadCursor
		}
		raw = raw[n:]
	}
	if len(ids) == 0 {
		return nil, true, errBadCursor
	}
	return ids, true, nil
}
