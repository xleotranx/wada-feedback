package service

import (
	"bytes"
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"image"
	"image/color"
	_ "image/gif"
	"image/jpeg"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"time"

	"wada-feedback/internal/store/db"
)

const (
	MaxUploadBytes        = 5 << 20 // 5 MB
	maxImageDim           = 1600
	maxDecodeDim          = 10000
	maxDecodePixels       = 25_000_000 // bounds decoded memory (~100 MB RGBA, ~200 MB 16-bit)
	maxPostAttachments    = 3
	maxCommentAttachments = 2
	orphanAttachmentTTL   = 24 * time.Hour
)

type Attachment struct {
	ID     int64  `json:"id"`
	URL    string `json:"url"`
	Mime   string `json:"mime"`
	Width  int64  `json:"width"`
	Height int64  `json:"height"`
	Size   int64  `json:"size"`
}

func toAttachment(a db.Attachment) Attachment {
	return Attachment{
		ID: a.ID,
		// The filename version makes the URL immutable even when SQLite reuses
		// a deleted attachment's rowid for the next upload.
		URL:    fmt.Sprintf("/api/attachments/%d?v=%s", a.ID, a.Filename),
		Mime:   a.Mime,
		Width:  a.Width,
		Height: a.Height,
		Size:   a.SizeBytes,
	}
}

func toAttachments(rows []db.Attachment) []Attachment {
	if len(rows) == 0 {
		return nil
	}
	out := make([]Attachment, len(rows))
	for i, r := range rows {
		out[i] = toAttachment(r)
	}
	return out
}

// UploadAttachment validates, resizes, strips metadata by re-encoding, and persists an uploaded image.
func (s *Service) UploadAttachment(ctx context.Context, u *User, origName string, raw []byte) (*Attachment, error) {
	if u == nil {
		return nil, ErrUnauthorized
	}
	if len(raw) == 0 || len(raw) > MaxUploadBytes {
		return nil, invalid("file_too_large", "Images must be under 5 MB.")
	}
	cfg, format, err := image.DecodeConfig(bytes.NewReader(raw))
	if err != nil || (format != "png" && format != "jpeg" && format != "gif") {
		return nil, invalid("invalid_image", "Please upload a PNG, JPEG, or GIF image.")
	}
	if cfg.Width <= 0 || cfg.Height <= 0 || cfg.Width > maxDecodeDim || cfg.Height > maxDecodeDim ||
		int64(cfg.Width)*int64(cfg.Height) > maxDecodePixels {
		return nil, invalid("image_too_large", "Image dimensions are too large.")
	}
	// Decode one of a few large images at a time; the pixel cap bounds one
	// request, not aggregate memory.
	s.decodeSem <- struct{}{}
	defer func() { <-s.decodeSem }()
	img, _, err := image.Decode(bytes.NewReader(raw))
	if err != nil {
		return nil, invalid("invalid_image", "We couldn't read that image file.")
	}

	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	if w > maxImageDim || h > maxImageDim {
		if w >= h {
			h = max(1, h*maxImageDim/w)
			w = maxImageDim
		} else {
			w = max(1, w*maxImageDim/h)
			h = maxImageDim
		}
		img = resizeBilinear(img, w, h)
	}
	// Go's JPEG decoder ignores EXIF orientation, and re-encoding drops the tag,
	// so rotate now or phone photos arrive sideways with no way to fix them.
	if format == "jpeg" {
		if o := jpegOrientation(raw); o > 1 {
			img = applyOrientation(img, o)
			b = img.Bounds()
			w, h = b.Dx(), b.Dy()
		}
	}

	var buf bytes.Buffer
	var mimeType, ext string
	if format == "png" {
		if err := png.Encode(&buf, img); err != nil {
			return nil, err
		}
		mimeType, ext = "image/png", ".png"
	} else {
		if err := jpeg.Encode(&buf, img, &jpeg.Options{Quality: 85}); err != nil {
			return nil, err
		}
		mimeType, ext = "image/jpeg", ".jpg"
	}

	release, err := s.reserveUpload(ctx, int64(buf.Len()))
	if err != nil {
		return nil, err
	}
	defer release()

	rb := make([]byte, 16)
	if _, err := rand.Read(rb); err != nil {
		return nil, err
	}
	filename := hex.EncodeToString(rb) + ext
	if err := os.MkdirAll(s.opts.UploadsDir, 0o750); err != nil {
		return nil, err
	}
	dst := filepath.Join(s.opts.UploadsDir, filename)
	tmp := dst + ".tmp"
	if err := os.WriteFile(tmp, buf.Bytes(), 0o640); err != nil {
		_ = os.Remove(tmp) // a partial write (e.g. disk full) must not linger
		return nil, err
	}
	if err := os.Rename(tmp, dst); err != nil {
		_ = os.Remove(tmp)
		return nil, err
	}

	origName = cleanLine(filepath.Base(origName))
	if runeLen(origName) > 120 {
		origName = string([]rune(origName)[:120])
	}
	row, err := s.store.CreateAttachment(ctx, db.CreateAttachmentParams{
		UploaderID: u.ID,
		Filename:   filename,
		OrigName:   origName,
		Mime:       mimeType,
		SizeBytes:  int64(buf.Len()),
		Width:      int64(w),
		Height:     int64(h),
	})
	if err != nil {
		_ = os.Remove(dst)
		return nil, err
	}
	att := toAttachment(row)
	return &att, nil
}

// OpenAttachment returns attachment metadata and disk path if visible to viewer.
func (s *Service) OpenAttachment(ctx context.Context, viewer *User, id int64) (Attachment, string, error) {
	if viewer == nil && s.IsPrivateBoard(ctx) {
		return Attachment{}, "", ErrUnauthorized
	}
	row, err := s.store.GetAttachment(ctx, id)
	if isNoRows(err) {
		return Attachment{}, "", ErrAttachmentNotFound
	}
	if err != nil {
		return Attachment{}, "", err
	}
	if !row.PostID.Valid && !row.CommentID.Valid {
		// Unattached draft images are visible only to their uploader (or admins).
		if viewer == nil || (viewer.ID != row.UploaderID && !viewer.Admin()) {
			return Attachment{}, "", ErrAttachmentNotFound
		}
	}
	clean := filepath.Base(row.Filename)
	if clean == "." || clean == ".." || strings.Contains(clean, string(filepath.Separator)) {
		return Attachment{}, "", ErrAttachmentNotFound
	}
	return toAttachment(row), filepath.Join(s.opts.UploadsDir, clean), nil
}

// DeleteAttachment removes an unattached image (uploader/admin) or attached image (admin, or post author while open).
func (s *Service) DeleteAttachment(ctx context.Context, u *User, id int64) error {
	if u == nil {
		return ErrUnauthorized
	}
	var filename string
	err := s.store.Tx(ctx, func(q *db.Queries) error {
		row, err := q.GetAttachment(ctx, id)
		if isNoRows(err) {
			return ErrAttachmentNotFound
		}
		if err != nil {
			return err
		}
		if !u.Admin() {
			if row.UploaderID != u.ID {
				return ErrForbidden
			}
			if row.CommentID.Valid {
				return ErrForbidden
			}
			if row.PostID.Valid {
				meta, err := q.GetPostMeta(ctx, row.PostID.Int64)
				if err != nil {
					return err
				}
				if meta.AuthorID != u.ID || StatusKind(meta.Status) != KindOpen {
					return ErrNotEditable
				}
			}
		}
		filename = row.Filename
		return q.DeleteAttachment(ctx, id)
	})
	if err != nil {
		return err
	}
	s.removeFiles([]string{filename})
	return nil
}

func (s *Service) removeFiles(filenames []string) {
	for _, fn := range filenames {
		if fn == "" {
			continue
		}
		clean := filepath.Base(fn)
		if clean == "." || clean == ".." || strings.Contains(clean, string(filepath.Separator)) {
			s.log.Warn("skip unsafe attachment filename", "file", fn)
			continue
		}
		p := filepath.Join(s.opts.UploadsDir, clean)
		if err := os.Remove(p); err != nil && !os.IsNotExist(err) {
			s.log.Warn("remove attachment file", "file", fn, "err", err)
		}
	}
}

func (s *Service) cleanupOrphanAttachments(ctx context.Context) error {
	cutoff := s.Now().Add(-orphanAttachmentTTL).Unix()
	rows, err := s.store.ListOrphanAttachmentsBefore(ctx, cutoff)
	if err != nil {
		return err
	}
	for _, r := range rows {
		// The scan above and this delete are not one transaction: the image may
		// have been attached to a post or comment in between. Only delete the
		// row (and file) if it is still an orphan.
		n, err := s.store.DeleteOrphanAttachment(ctx, r.ID)
		if err != nil {
			return err
		}
		if n == 0 {
			continue
		}
		s.removeFiles([]string{r.Filename})
	}
	return nil
}

// cleanupOrphanFiles removes files left by a crash between rename and insert,
// and stale temp files from failed writes. Only files older than the orphan TTL
// are touched, so an upload in flight is never deleted.
func (s *Service) cleanupOrphanFiles(ctx context.Context) error {
	entries, err := os.ReadDir(s.opts.UploadsDir)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return err
	}
	rows, err := s.store.ListAttachmentFilenames(ctx)
	if err != nil {
		return err
	}
	known := make(map[string]struct{}, len(rows))
	for _, name := range rows {
		known[name] = struct{}{}
	}
	cutoff := s.Now().Add(-orphanAttachmentTTL)
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		name := entry.Name()
		if _, ok := known[name]; ok {
			continue
		}
		info, err := entry.Info()
		if err != nil {
			continue
		}
		if info.ModTime().After(cutoff) {
			continue
		}
		if err := os.Remove(filepath.Join(s.opts.UploadsDir, name)); err != nil && !os.IsNotExist(err) {
			s.log.Warn("remove orphan upload", "file", name, "err", err)
		}
	}
	return nil
}

// reserveUpload holds the upload lock across the quota check, file write, and
// insert, so two requests cannot both fit under the cap.
func (s *Service) reserveUpload(ctx context.Context, size int64) (func(), error) {
	if s.opts.StorageQuotaBytes <= 0 {
		return func() {}, nil
	}
	s.uploadMu.Lock()
	used, err := s.store.SumAttachmentBytes(ctx)
	if err != nil {
		s.uploadMu.Unlock()
		return nil, err
	}
	// Stop at 90% so the admin has room to clean up before the disk fills.
	limit := s.opts.StorageQuotaBytes - s.opts.StorageQuotaBytes/10
	if used+size > limit {
		s.uploadMu.Unlock()
		return nil, newErr(KindTooLarge, "storage_full", "Image storage is almost full. Ask an admin to free space.")
	}
	return s.uploadMu.Unlock, nil
}

func dedupeIDs(ids []int64) []int64 {
	if len(ids) == 0 {
		return nil
	}
	seen := make(map[int64]struct{}, len(ids))
	out := make([]int64, 0, len(ids))
	for _, id := range ids {
		if id <= 0 {
			continue
		}
		if _, ok := seen[id]; ok {
			continue
		}
		seen[id] = struct{}{}
		out = append(out, id)
	}
	return out
}

func attachIDsToPost(ctx context.Context, q *db.Queries, postID, uploaderID int64, ids []int64) error {
	ids = dedupeIDs(ids)
	if len(ids) > maxPostAttachments {
		return invalid("too_many_images", fmt.Sprintf("You can attach up to %d images per idea.", maxPostAttachments))
	}
	for _, aid := range ids {
		n, err := q.AttachToPost(ctx, db.AttachToPostParams{
			PostID:     sql.NullInt64{Int64: postID, Valid: true},
			ID:         aid,
			UploaderID: uploaderID,
		})
		if err != nil {
			return err
		}
		if n == 0 {
			return invalid("invalid_attachment", "One of the uploaded images is no longer available.")
		}
	}
	return nil
}

// resizeBilinear scales src to w x h using pure Go stdlib.
func resizeBilinear(src image.Image, w, h int) *image.NRGBA {
	sb := src.Bounds()
	sw, sh := sb.Dx(), sb.Dy()
	dst := image.NewNRGBA(image.Rect(0, 0, w, h))
	if sw <= 1 || sh <= 1 {
		c := color.NRGBAModel.Convert(src.At(sb.Min.X, sb.Min.Y)).(color.NRGBA)
		for y := range h {
			for x := range w {
				dst.SetNRGBA(x, y, c)
			}
		}
		return dst
	}
	for y := range h {
		fy := float64(y) * float64(sh-1) / float64(max(1, h-1))
		y0 := int(fy)
		y1 := min(y0+1, sh-1)
		wy := fy - float64(y0)
		for x := range w {
			fx := float64(x) * float64(sw-1) / float64(max(1, w-1))
			x0 := int(fx)
			x1 := min(x0+1, sw-1)
			wx := fx - float64(x0)

			c00 := color.NRGBAModel.Convert(src.At(sb.Min.X+x0, sb.Min.Y+y0)).(color.NRGBA)
			c10 := color.NRGBAModel.Convert(src.At(sb.Min.X+x1, sb.Min.Y+y0)).(color.NRGBA)
			c01 := color.NRGBAModel.Convert(src.At(sb.Min.X+x0, sb.Min.Y+y1)).(color.NRGBA)
			c11 := color.NRGBAModel.Convert(src.At(sb.Min.X+x1, sb.Min.Y+y1)).(color.NRGBA)

			lerp := func(a, b, c, d uint8) uint8 {
				top := float64(a)*(1-wx) + float64(b)*wx
				bot := float64(c)*(1-wx) + float64(d)*wx
				return uint8(top*(1-wy) + bot*wy + 0.5)
			}
			dst.SetNRGBA(x, y, color.NRGBA{
				R: lerp(c00.R, c10.R, c01.R, c11.R),
				G: lerp(c00.G, c10.G, c01.G, c11.G),
				B: lerp(c00.B, c10.B, c01.B, c11.B),
				A: lerp(c00.A, c10.A, c01.A, c11.A),
			})
		}
	}
	return dst
}

// jpegOrientation returns the EXIF orientation (1-8) of a JPEG, or 1 when the
// file has no readable orientation tag.
func jpegOrientation(raw []byte) int {
	if len(raw) < 4 || raw[0] != 0xFF || raw[1] != 0xD8 {
		return 1
	}
	for i := 2; i+1 < len(raw); {
		if raw[i] != 0xFF {
			return 1
		}
		for i < len(raw) && raw[i] == 0xFF {
			i++
		}
		if i >= len(raw) {
			return 1
		}
		marker := raw[i]
		i++
		// Standalone markers carry no length. SOS and EOI end the metadata:
		// anything after them is scan data or trailing junk, not EXIF.
		if marker == 0xD9 || marker == 0xDA {
			return 1
		}
		if marker == 0x01 || (marker >= 0xD0 && marker <= 0xD8) {
			continue
		}
		if i+2 > len(raw) {
			return 1
		}
		n := int(raw[i])<<8 | int(raw[i+1])
		if n < 2 || i+n > len(raw) {
			return 1
		}
		payload := raw[i+2 : i+n]
		if marker == 0xE1 && len(payload) >= 6 && string(payload[:6]) == "Exif\x00\x00" {
			if o := exifOrientation(payload[6:]); o != 0 {
				return o
			}
		}
		i += n
	}
	return 1
}

// exifOrientation reads tag 0x0112 from IFD0 of a TIFF/EXIF block.
func exifOrientation(t []byte) int {
	if len(t) < 8 {
		return 0
	}
	var bo binary.ByteOrder
	switch string(t[:2]) {
	case "II":
		bo = binary.LittleEndian
	case "MM":
		bo = binary.BigEndian
	default:
		return 0
	}
	if bo.Uint16(t[2:4]) != 42 {
		return 0
	}
	off := int(bo.Uint32(t[4:8]))
	if off < 8 || off > len(t)-2 {
		return 0
	}
	count := int(bo.Uint16(t[off : off+2]))
	for p := off + 2; count > 0; count-- {
		if p > len(t)-12 {
			return 0
		}
		if bo.Uint16(t[p:p+2]) == 0x0112 && bo.Uint16(t[p+2:p+4]) == 3 &&
			bo.Uint32(t[p+4:p+8]) == 1 {
			if v := int(bo.Uint16(t[p+8 : p+10])); v >= 1 && v <= 8 {
				return v
			}
			return 0
		}
		p += 12
	}
	return 0
}

// applyOrientation bakes an EXIF orientation into pixels.
func applyOrientation(src image.Image, o int) image.Image {
	if o <= 1 || o > 8 {
		return src
	}
	b := src.Bounds()
	w, h := b.Dx(), b.Dy()
	dw, dh := w, h
	if o >= 5 {
		dw, dh = h, w
	}
	dst := image.NewNRGBA(image.Rect(0, 0, dw, dh))
	for y := range h {
		for x := range w {
			var dx, dy int
			switch o {
			case 2:
				dx, dy = w-1-x, y
			case 3:
				dx, dy = w-1-x, h-1-y
			case 4:
				dx, dy = x, h-1-y
			case 5:
				dx, dy = y, x
			case 6:
				dx, dy = h-1-y, x
			case 7:
				dx, dy = h-1-y, w-1-x
			case 8:
				dx, dy = y, w-1-x
			}
			c := color.NRGBAModel.Convert(src.At(b.Min.X+x, b.Min.Y+y)).(color.NRGBA)
			dst.SetNRGBA(dx, dy, c)
		}
	}
	return dst
}
