package service

import (
	"image"
	"image/color"
	"math/rand"
	"testing"
)

func qcEXIFTIFF(o int, bigEndian bool) []byte {
	t := make([]byte, 26)
	var put16 func([]byte, uint16)
	var put32 func([]byte, uint32)
	if bigEndian {
		copy(t, "MM")
		put16 = func(b []byte, v uint16) { b[0], b[1] = byte(v>>8), byte(v) }
		put32 = func(b []byte, v uint32) {
			b[0], b[1], b[2], b[3] = byte(v>>24), byte(v>>16), byte(v>>8), byte(v)
		}
	} else {
		copy(t, "II")
		put16 = func(b []byte, v uint16) { b[0], b[1] = byte(v), byte(v>>8) }
		put32 = func(b []byte, v uint32) {
			b[0], b[1], b[2], b[3] = byte(v), byte(v>>8), byte(v>>16), byte(v>>24)
		}
	}
	put16(t[2:], 42)
	put32(t[4:], 8)
	put16(t[8:], 1)          // one IFD entry
	put16(t[10:], 0x0112)    // orientation
	put16(t[12:], 3)         // SHORT
	put32(t[14:], 1)         // count
	put16(t[18:], uint16(o)) // value fits in the 4-byte field
	put32(t[22:], 0)         // no next IFD
	return t
}

func qcEXIFJPEG(jpg []byte, o int, bigEndian bool) []byte {
	payload := append([]byte("Exif\x00\x00"), qcEXIFTIFF(o, bigEndian)...)
	n := len(payload) + 2
	seg := append([]byte{0xFF, 0xE1, byte(n >> 8), byte(n)}, payload...)
	out := append([]byte{}, jpg[:2]...)
	out = append(out, seg...)
	out = append(out, jpg[2:]...)
	return out
}

func TestJPEGOrientationParser(t *testing.T) {
	base := []byte{0xFF, 0xD8, 0xFF, 0xD9}
	for o := 1; o <= 8; o++ {
		for _, bigEndian := range []bool{false, true} {
			raw := qcEXIFJPEG(base, o, bigEndian)
			if got := jpegOrientation(raw); got != o {
				t.Fatalf("bigEndian=%v orientation %d parsed as %d", bigEndian, o, got)
			}
		}
	}
	if got := jpegOrientation(base); got != 1 {
		t.Fatalf("plain jpeg orientation = %d, want 1", got)
	}
	// A truncated APP1 must fall back to 1, not panic.
	raw := qcEXIFJPEG(base, 6, false)
	if got := jpegOrientation(raw[:len(raw)-5]); got != 1 {
		t.Fatalf("truncated orientation = %d, want 1", got)
	}
	// EXIF after EOI is trailing junk, not metadata.
	trailing := append(append([]byte{}, base...), qcEXIFJPEG(base, 6, false)...)
	if got := jpegOrientation(trailing); got != 1 {
		t.Fatalf("trailing orientation = %d, want 1", got)
	}
}

func TestJPEGOrientationParserNeverPanics(t *testing.T) {
	rng := rand.New(rand.NewSource(7))
	for i := 0; i < 10000; i++ {
		b := make([]byte, rng.Intn(256))
		if _, err := rng.Read(b); err != nil {
			t.Fatal(err)
		}
		if len(b) >= 2 {
			b[0], b[1] = 0xFF, 0xD8
		}
		jpegOrientation(b)
	}
}

func TestApplyOrientation(t *testing.T) {
	src := image.NewNRGBA(image.Rect(0, 0, 2, 1))
	red := color.NRGBA{R: 255, A: 255}
	blue := color.NRGBA{B: 255, A: 255}
	src.SetNRGBA(0, 0, red)
	src.SetNRGBA(1, 0, blue)

	for _, tc := range []struct {
		o      int
		w, h   int
		pixels []color.NRGBA
	}{
		{1, 2, 1, []color.NRGBA{red, blue}},
		{2, 2, 1, []color.NRGBA{blue, red}},
		{3, 2, 1, []color.NRGBA{blue, red}},
		{4, 2, 1, []color.NRGBA{red, blue}},
		{5, 1, 2, []color.NRGBA{red, blue}},
		{6, 1, 2, []color.NRGBA{red, blue}},
		{7, 1, 2, []color.NRGBA{blue, red}},
		{8, 1, 2, []color.NRGBA{blue, red}},
	} {
		dst := applyOrientation(src, tc.o)
		if b := dst.Bounds(); b.Dx() != tc.w || b.Dy() != tc.h {
			t.Fatalf("orientation %d bounds = %dx%d, want %dx%d", tc.o, b.Dx(), b.Dy(), tc.w, tc.h)
		}
		for y := range tc.h {
			for x := range tc.w {
				got := color.NRGBAModel.Convert(dst.At(x, y)).(color.NRGBA)
				if want := tc.pixels[y*tc.w+x]; got != want {
					t.Fatalf("orientation %d pixel (%d,%d) = %+v, want %+v", tc.o, x, y, got, want)
				}
			}
		}
	}
}
