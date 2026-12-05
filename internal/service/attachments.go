package service

import (
	"bytes"
	"context"
	"crypto/rand"
	"database/sql"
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
		ID:     a.ID,
		URL:    fmt.Sprintf("/api/attachments/%d", a.ID),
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
	if cfg.Width <= 0 || cfg.Height <= 0 || cfg.Width > maxDecodeDim || cfg.Height > maxDecodeDim {
		return nil, invalid("image_too_large", "Image dimensions are too large.")
	}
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
	row, err := s.store.GetAttachment(ctx, id)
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
			meta, err := s.store.GetPostMeta(ctx, row.PostID.Int64)
			if err != nil {
				return err
			}
			if meta.AuthorID != u.ID || StatusKind(meta.Status) != KindOpen {
				return ErrNotEditable
			}
		}
	}
	if err := s.store.DeleteAttachment(ctx, id); err != nil {
		return err
	}
	s.removeFiles([]string{row.Filename})
	return nil
}

func (s *Service) removeFiles(filenames []string) {
	for _, fn := range filenames {
		if fn == "" {
			continue
		}
		p := filepath.Join(s.opts.UploadsDir, filepath.Base(fn))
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
		if err := s.store.DeleteAttachment(ctx, r.ID); err != nil {
			return err
		}
		s.removeFiles([]string{r.Filename})
	}
	return nil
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
