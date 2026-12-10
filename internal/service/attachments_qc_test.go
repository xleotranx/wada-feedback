package service_test

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"hash/crc32"
	"image"
	"image/color"
	"image/jpeg"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"wada-feedback/internal/service"
)

// qcPNGHeader is enough for image.DecodeConfig: a valid IHDR with no pixels.
func qcPNGHeader(w, h int) []byte {
	var b bytes.Buffer
	b.Write([]byte{0x89, 'P', 'N', 'G', '\r', '\n', 0x1a, '\n'})
	ihdr := make([]byte, 13)
	binary.BigEndian.PutUint32(ihdr[0:], uint32(w))
	binary.BigEndian.PutUint32(ihdr[4:], uint32(h))
	ihdr[8], ihdr[9] = 8, 6
	chunk := append([]byte{0, 0, 0, 13}, []byte("IHDR")...)
	chunk = append(chunk, ihdr...)
	var crc [4]byte
	binary.BigEndian.PutUint32(crc[:], crc32.ChecksumIEEE(chunk[4:]))
	chunk = append(chunk, crc[:]...)
	b.Write(chunk)
	return b.Bytes()
}

func qcWithEXIFOrientation(jpg []byte, o int) []byte {
	// Little-endian TIFF with one IFD0 entry: orientation (0x0112) = o.
	tiff := []byte{
		'I', 'I', 0x2A, 0x00, 0x08, 0x00, 0x00, 0x00,
		0x01, 0x00,
		0x12, 0x01, 0x03, 0x00, 0x01, 0x00, 0x00, 0x00, byte(o), 0x00, 0x00, 0x00,
		0x00, 0x00, 0x00, 0x00,
	}
	payload := append([]byte("Exif\x00\x00"), tiff...)
	n := len(payload) + 2
	seg := append([]byte{0xFF, 0xE1, byte(n >> 8), byte(n)}, payload...)
	out := append([]byte{}, jpg[:2]...)
	out = append(out, seg...)
	out = append(out, jpg[2:]...)
	return out
}

func TestUploadRejectsPixelBombBeforeDecode(t *testing.T) {
	svc, fm := newTestService(t)
	ctx := context.Background()
	u := signIn(t, svc, fm, "bomb@example.com")

	// 10000x10000 passes the per-dimension cap but would allocate ~400 MB.
	if _, err := svc.UploadAttachment(ctx, u, "bomb.png", qcPNGHeader(10000, 10000)); err == nil {
		t.Fatal("10000x10000 image accepted")
	} else {
		assertCode(t, err, "image_too_large")
	}
	if _, err := svc.UploadAttachment(ctx, u, "bomb.png", qcPNGHeader(6000, 5000)); err == nil {
		t.Fatal("30 MP image accepted")
	} else {
		assertCode(t, err, "image_too_large")
	}
	// Exactly at the pixel cap it gets past the guard and fails as a corrupt image.
	if _, err := svc.UploadAttachment(ctx, u, "corrupt.png", qcPNGHeader(4000, 4000)); err == nil {
		t.Fatal("header-only PNG accepted")
	} else {
		assertCode(t, err, "invalid_image")
	}
}

func TestUploadAppliesJPEGOrientation(t *testing.T) {
	svc, fm := newTestService(t)
	ctx := context.Background()
	u := signIn(t, svc, fm, "phone@example.com")

	img := image.NewRGBA(image.Rect(0, 0, 2, 1))
	img.Set(0, 0, color.RGBA{R: 255, A: 255})
	img.Set(1, 0, color.RGBA{B: 255, A: 255})
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, img, &jpeg.Options{Quality: 100}); err != nil {
		t.Fatal(err)
	}
	att, err := svc.UploadAttachment(ctx, u, "phone.jpg", qcWithEXIFOrientation(buf.Bytes(), 6))
	if err != nil {
		t.Fatal(err)
	}
	if att.Width != 1 || att.Height != 2 {
		t.Fatalf("oriented attachment = %dx%d, want 1x2", att.Width, att.Height)
	}
	_, path, err := svc.OpenAttachment(ctx, u, att.ID)
	if err != nil {
		t.Fatal(err)
	}
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	stored, err := io.ReadAll(f)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(stored, []byte("Exif")) {
		t.Fatal("EXIF metadata survived re-encoding")
	}
	out, err := jpeg.Decode(bytes.NewReader(stored))
	if err != nil {
		t.Fatal(err)
	}
	if b := out.Bounds(); b.Dx() != 1 || b.Dy() != 2 {
		t.Fatalf("stored image bounds = %v, want 1x2", b)
	}

	// Orientation applies after the long-edge resize: 2000x1000 becomes 800x1600.
	big := image.NewRGBA(image.Rect(0, 0, 2000, 1000))
	buf.Reset()
	if err := jpeg.Encode(&buf, big, &jpeg.Options{Quality: 80}); err != nil {
		t.Fatal(err)
	}
	tall, err := svc.UploadAttachment(ctx, u, "tall.jpg", qcWithEXIFOrientation(buf.Bytes(), 6))
	if err != nil {
		t.Fatal(err)
	}
	if tall.Width != 800 || tall.Height != 1600 {
		t.Fatalf("resized oriented attachment = %dx%d, want 800x1600", tall.Width, tall.Height)
	}
}

func TestDeleteAttachmentRejectsNilUser(t *testing.T) {
	svc, _ := newTestService(t)
	if err := svc.DeleteAttachment(context.Background(), nil, 1); !errors.Is(err, service.ErrUnauthorized) {
		t.Fatalf("nil user delete = %v, want ErrUnauthorized", err)
	}
}

func TestCreatePostSubmissionReplay(t *testing.T) {
	svc, fm := newTestService(t)
	ctx := context.Background()
	author := signIn(t, svc, fm, "author@example.com")
	other := signIn(t, svc, fm, "other@example.com")
	att, err := svc.UploadAttachment(ctx, author, "screen.png", makeTestPNG(t, 20, 20))
	if err != nil {
		t.Fatal(err)
	}
	in := service.CreatePostInput{Title: "An idea with a screenshot", SubmissionID: "same-attempt", AttachmentIDs: []int64{att.ID}}
	post, err := svc.CreatePost(ctx, author, in)
	if err != nil {
		t.Fatal(err)
	}
	before := len(fm.sent)
	replayed, err := svc.CreatePost(ctx, author, in)
	if err != nil || replayed.ID != post.ID || len(replayed.Attachments) != 1 || replayed.Votes != 1 || len(fm.sent) != before {
		t.Fatalf("replay changed the post or notification side effects: %+v, %v", replayed, err)
	}
	in.AttachmentIDs = nil
	otherPost, err := svc.CreatePost(ctx, other, in)
	if err != nil || otherPost.ID == post.ID {
		t.Fatalf("submission ID must be scoped to the actor: %+v, %v", otherPost, err)
	}
}

func TestOrphanCleanupRechecksAttachmentAfterScan(t *testing.T) {
	fm := &fakeMail{}
	svc, st := newTestServiceWithStore(t, fm)
	ctx := context.Background()
	u := signIn(t, svc, fm, "draft@example.com")

	att, err := svc.UploadAttachment(ctx, u, "draft.png", makeTestPNG(t, 20, 20))
	if err != nil {
		t.Fatal(err)
	}
	// Make it look old so the cleanup scan picks it up.
	if _, err := st.DB.ExecContext(ctx,
		`UPDATE attachments SET created_at = ? WHERE id = ?`,
		time.Now().Add(-48*time.Hour).Unix(), att.ID); err != nil {
		t.Fatal(err)
	}
	rows, err := st.ListOrphanAttachmentsBefore(ctx, time.Now().Add(-24*time.Hour).Unix())
	if err != nil || len(rows) != 1 {
		t.Fatalf("orphan scan = %v, %v; want one row", rows, err)
	}

	// Another request attaches the image between the scan and the delete.
	if _, err := svc.CreatePost(ctx, u, service.CreatePostInput{
		Title: "Draft is now a post", AttachmentIDs: []int64{att.ID},
	}); err != nil {
		t.Fatal(err)
	}
	if err := svc.Cleanup(ctx); err != nil {
		t.Fatal(err)
	}
	if _, _, err := svc.OpenAttachment(ctx, u, att.ID); err != nil {
		t.Fatalf("cleanup deleted an attached image: %v", err)
	}
	n, err := st.DeleteOrphanAttachment(ctx, att.ID)
	if err != nil {
		t.Fatal(err)
	}
	if n != 0 {
		t.Fatal("cleanup deleted an attachment that was attached after the scan")
	}
	if _, _, err := svc.OpenAttachment(ctx, u, att.ID); err != nil {
		t.Fatalf("attachment lost after cleanup: %v", err)
	}
}

func TestDeleteAttachmentSkipsUnsafeFilename(t *testing.T) {
	fm := &fakeMail{}
	svc, st := newTestServiceWithStore(t, fm)
	ctx := context.Background()
	u := signIn(t, svc, fm, "cleanup@example.com")

	att, err := svc.UploadAttachment(ctx, u, "one.png", makeTestPNG(t, 10, 10))
	if err != nil {
		t.Fatal(err)
	}
	_, path, err := svc.OpenAttachment(ctx, u, att.ID)
	if err != nil {
		t.Fatal(err)
	}
	dir := filepath.Dir(path)
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	// A filename of "." must never make removeFiles delete the upload dir.
	if _, err := st.DB.ExecContext(ctx, `UPDATE attachments SET filename = '.' WHERE id = ?`, att.ID); err != nil {
		t.Fatal(err)
	}
	if err := svc.DeleteAttachment(ctx, u, att.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(dir); err != nil {
		t.Fatalf("uploads dir removed by unsafe filename: %v", err)
	}
}

func TestAttachmentURLVersionsByFile(t *testing.T) {
	svc, fm := newTestService(t)
	ctx := context.Background()
	u := signIn(t, svc, fm, "cache@example.com")

	first, err := svc.UploadAttachment(ctx, u, "one.png", makeTestPNG(t, 10, 10))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(first.URL, "?v=") {
		t.Fatalf("attachment URL is not versioned: %s", first.URL)
	}
	if err := svc.DeleteAttachment(ctx, u, first.ID); err != nil {
		t.Fatal(err)
	}
	second, err := svc.UploadAttachment(ctx, u, "two.png", makeTestPNG(t, 10, 10))
	if err != nil {
		t.Fatal(err)
	}
	if second.ID == first.ID {
		t.Fatalf("attachment id %d was reused", first.ID)
	}
	if second.URL == first.URL {
		t.Fatalf("new upload %d kept the same cache URL", second.ID)
	}
}
