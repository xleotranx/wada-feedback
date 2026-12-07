package service

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/base64"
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
	"regexp"
	"strconv"
	"strings"
	"time"

	"wada-feedback/internal/store"
)

const (
	MaxUploadBytes        = 5 << 20
	maxImageDim           = 1600
	maxDecodeDim          = 10000
	maxDecodePixels       = 16_000_000
	maxPostAttachments    = 3
	maxCommentAttachments = 2
	orphanAttachmentTTL   = 24 * time.Hour

	settingAccentColor = "accent_color"
	settingLogoPNG     = "logo_png"
	settingLogoVersion = "logo_version"
	maxLogoUploadBytes = 2 << 20
	maxLogoDim         = 512
	maxLogoStoredBytes = 512 << 10
)

type Attachment struct {
	ID     int64  `json:"id"`
	URL    string `json:"url"`
	Mime   string `json:"mime"`
	Width  int64  `json:"width"`
	Height int64  `json:"height"`
	Size   int64  `json:"size"`
}

func toAttachment(a store.Attachment) Attachment {
	return Attachment{ID: a.ID, URL: fmt.Sprintf("/api/attachments/%d?v=%s", a.ID, a.Filename), Mime: a.Mime, Width: a.Width, Height: a.Height, Size: a.SizeBytes}
}

func toAttachments(rows []store.Attachment) []Attachment {
	if len(rows) == 0 {
		return nil
	}
	return mapSlice(rows, toAttachment)
}

func safeBaseName(fn string) (string, bool) {
	c := filepath.Base(fn)
	return c, fn != "" && c != "." && c != ".." && !strings.Contains(c, string(filepath.Separator))
}

func (s *Service) decodeAndResize(raw []byte, maxBytes, maxDim int, tooLargeMsg string) (image.Image, string, error) {
	if len(raw) == 0 || len(raw) > maxBytes {
		return nil, "", invalid("file_too_large", tooLargeMsg)
	}
	cfg, format, err := image.DecodeConfig(bytes.NewReader(raw))
	if err != nil || (format != "png" && format != "jpeg" && format != "gif") {
		return nil, "", invalid("invalid_image", "Please upload a PNG, JPEG, or GIF image.")
	}
	if cfg.Width <= 0 || cfg.Height <= 0 || cfg.Width > maxDecodeDim || cfg.Height > maxDecodeDim || int64(cfg.Width)*int64(cfg.Height) > maxDecodePixels {
		return nil, "", invalid("image_too_large", "Image dimensions are too large.")
	}
	s.decodeSem <- struct{}{}
	defer func() { <-s.decodeSem }()
	img, _, err := image.Decode(bytes.NewReader(raw))
	if err != nil {
		return nil, "", invalid("invalid_image", "We couldn't read that image file.")
	}
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	if w > maxDim || h > maxDim {
		if w >= h {
			h, w = max(1, h*maxDim/w), maxDim
		} else {
			w, h = max(1, w*maxDim/h), maxDim
		}
		img = resizeBilinear(img, w, h)
	}
	if format == "jpeg" {
		if o := jpegOrientation(raw); o > 1 {
			img = applyOrientation(img, o)
		}
	}
	return img, format, nil
}

func (s *Service) UploadAttachment(ctx context.Context, u *User, origName string, raw []byte) (*Attachment, error) {
	if err := requireUser(u); err != nil {
		return nil, err
	}
	img, format, err := s.decodeAndResize(raw, MaxUploadBytes, maxImageDim, "Images must be under 5 MB.")
	if err != nil {
		return nil, err
	}
	b := img.Bounds()
	var buf bytes.Buffer
	mimeType, ext := "image/jpeg", ".jpg"
	if format == "png" {
		err, mimeType, ext = png.Encode(&buf, img), "image/png", ".png"
	} else {
		err = jpeg.Encode(&buf, img, &jpeg.Options{Quality: 85})
	}
	if err != nil {
		return nil, err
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
	if err := os.WriteFile(dst+".tmp", buf.Bytes(), 0o640); err != nil {
		_ = os.Remove(dst + ".tmp")
		return nil, err
	}
	if err := os.Rename(dst+".tmp", dst); err != nil {
		_ = os.Remove(dst + ".tmp")
		return nil, err
	}
	origName = cleanLine(filepath.Base(origName))
	if runeLen(origName) > 120 {
		origName = string([]rune(origName)[:120])
	}
	row, err := s.store.CreateAttachment(ctx, u.ID, filename, origName, mimeType, int64(buf.Len()), int64(b.Dx()), int64(b.Dy()))
	if err != nil {
		_ = os.Remove(dst)
		return nil, err
	}
	att := toAttachment(row)
	return &att, nil
}

func (s *Service) OpenAttachment(ctx context.Context, viewer *User, id int64) (Attachment, string, error) {
	if viewer == nil && s.IsPrivateBoard(ctx) {
		return Attachment{}, "", ErrUnauthorized
	}
	row, err := s.store.GetAttachment(ctx, id)
	if isNoRows(err) {
		return Attachment{}, "", ErrAttachmentNotFound
	} else if err != nil {
		return Attachment{}, "", err
	}
	if !row.PostID.Valid && !row.CommentID.Valid && (viewer == nil || (viewer.ID != row.UploaderID && !viewer.Admin())) {
		return Attachment{}, "", ErrAttachmentNotFound
	}
	clean, ok := safeBaseName(row.Filename)
	if !ok {
		return Attachment{}, "", ErrAttachmentNotFound
	}
	return toAttachment(row), filepath.Join(s.opts.UploadsDir, clean), nil
}

func (s *Service) DeleteAttachment(ctx context.Context, u *User, id int64) error {
	if err := requireUser(u); err != nil {
		return err
	}
	var filename string
	if err := s.store.Tx(ctx, func(q *store.Queries) error {
		row, err := q.GetAttachment(ctx, id)
		if isNoRows(err) {
			return ErrAttachmentNotFound
		} else if err != nil {
			return err
		}
		if !u.Admin() && (row.UploaderID != u.ID || row.CommentID.Valid) {
			return ErrForbidden
		}
		if row.PostID.Valid {
			meta, err := q.GetPostMeta(ctx, row.PostID.Int64)
			if err != nil {
				return err
			}
			if meta.MergedIntoID.Valid {
				return ErrPostMerged
			}
			if !u.Admin() && (meta.AuthorID != u.ID || StatusKind(meta.Status) != KindOpen) {
				return ErrNotEditable
			}
		}
		filename = row.Filename
		return q.DeleteAttachment(ctx, id)
	}); err != nil {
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
		clean, ok := safeBaseName(fn)
		if !ok {
			s.log.Warn("skip unsafe attachment filename", "file", fn)
			continue
		}
		if err := os.Remove(filepath.Join(s.opts.UploadsDir, clean)); err != nil && !os.IsNotExist(err) {
			s.log.Warn("remove attachment file", "file", fn, "err", err)
		}
	}
}

func (s *Service) cleanupOrphanAttachments(ctx context.Context) error {
	rows, err := s.store.ListOrphanAttachmentsBefore(ctx, s.Now().Add(-orphanAttachmentTTL).Unix())
	if err != nil {
		return err
	}
	for _, r := range rows {
		if n, err := s.store.DeleteOrphanAttachment(ctx, r.ID); err != nil {
			return err
		} else if n > 0 {
			s.removeFiles([]string{r.Filename})
		}
	}
	return nil
}

func (s *Service) cleanupOrphanFiles(ctx context.Context) error {
	entries, err := os.ReadDir(s.opts.UploadsDir)
	if os.IsNotExist(err) {
		return nil
	} else if err != nil {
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
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		if _, ok := known[e.Name()]; !ok {
			if info, err := e.Info(); err == nil && !info.ModTime().After(cutoff) {
				if err := os.Remove(filepath.Join(s.opts.UploadsDir, e.Name())); err != nil && !os.IsNotExist(err) {
					s.log.Warn("remove orphan upload", "file", e.Name(), "err", err)
				}
			}
		}
	}
	return nil
}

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
	if used+size > s.opts.StorageQuotaBytes-s.opts.StorageQuotaBytes/10 {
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
		if _, ok := seen[id]; id > 0 && !ok {
			seen[id], out = struct{}{}, append(out, id)
		}
	}
	return out
}

func attachIDsToPost(ctx context.Context, q *store.Queries, postID, uploaderID int64, ids []int64) error {
	ids = dedupeIDs(ids)
	if len(ids) > maxPostAttachments {
		return invalid("too_many_images", fmt.Sprintf("You can attach up to %d images per idea.", maxPostAttachments))
	}
	for _, aid := range ids {
		if n, err := q.AttachToPost(ctx, postID, aid, uploaderID); err != nil {
			return err
		} else if n == 0 {
			return invalid("invalid_attachment", "One of the uploaded images is no longer available.")
		}
	}
	return nil
}

var hexColor = regexp.MustCompile(`^#[0-9a-fA-F]{6}$`)

func normalizeAccent(v string) (string, error) {
	v = strings.TrimSpace(v)
	if v == "" {
		return "", nil
	}
	if !hexColor.MatchString(v) {
		return "", invalid("invalid_setting", "Accent colour must look like #4f46e5.")
	}
	return strings.ToLower(v), nil
}

func (s *Service) logoURL(m map[string]string) string {
	if m[settingLogoPNG] == "" {
		return ""
	}
	return "/api/site/logo?v=" + m[settingLogoVersion]
}

func (s *Service) SetLogo(ctx context.Context, admin *User, raw []byte) (*AdminSettings, error) {
	if err := requireAdmin(admin); err != nil {
		return nil, err
	}
	img, _, err := s.decodeAndResize(raw, maxLogoUploadBytes, maxLogoDim, "Logos must be under 2 MB.")
	if err != nil {
		return nil, err
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		return nil, err
	}
	if buf.Len() > maxLogoStoredBytes {
		return nil, invalid("image_too_large", "That logo is too detailed; try a simpler or smaller image.")
	}
	if err := s.setBrandingKeys(ctx, map[string]string{
		settingLogoPNG: base64.StdEncoding.EncodeToString(buf.Bytes()), settingLogoVersion: strconv.FormatInt(s.Now().UnixNano(), 36),
	}); err != nil {
		return nil, err
	}
	return s.GetAdminSettings(ctx, admin)
}

func (s *Service) RemoveLogo(ctx context.Context, admin *User) (*AdminSettings, error) {
	if err := requireAdmin(admin); err != nil {
		return nil, err
	}
	if err := s.setBrandingKeys(ctx, map[string]string{settingLogoPNG: "", settingLogoVersion: ""}); err != nil {
		return nil, err
	}
	return s.GetAdminSettings(ctx, admin)
}

func (s *Service) setBrandingKeys(ctx context.Context, kv map[string]string) error {
	err := s.store.Tx(ctx, func(q *store.Queries) error {
		for k, v := range kv {
			if err := q.UpsertSetting(ctx, k, v); err != nil {
				return err
			}
		}
		return nil
	})
	s.invalidateSettings()
	return err
}

func (s *Service) Logo(ctx context.Context) []byte {
	v := s.settingsMap(ctx)[settingLogoPNG]
	if v == "" {
		return nil
	}
	b, _ := base64.StdEncoding.DecodeString(v)
	return b
}

func toNRGBA(src image.Image) *image.NRGBA {
	if n, ok := src.(*image.NRGBA); ok {
		return n
	}
	b := src.Bounds()
	w, h := b.Dx(), b.Dy()
	dst := image.NewNRGBA(image.Rect(0, 0, w, h))
	switch im := src.(type) {
	case *image.RGBA:
		for y := range h {
			so, do := im.PixOffset(b.Min.X, b.Min.Y+y), y*dst.Stride
			for range w {
				r, g, bl, a := im.Pix[so], im.Pix[so+1], im.Pix[so+2], im.Pix[so+3]
				if a == 255 {
					dst.Pix[do], dst.Pix[do+1], dst.Pix[do+2], dst.Pix[do+3] = r, g, bl, 255
				} else if a > 0 {
					dst.Pix[do], dst.Pix[do+1], dst.Pix[do+2], dst.Pix[do+3] = uint8(uint32(r)*255/uint32(a)), uint8(uint32(g)*255/uint32(a)), uint8(uint32(bl)*255/uint32(a)), a
				}
				so, do = so+4, do+4
			}
		}
	case *image.YCbCr:
		for y := range h {
			do := y * dst.Stride
			for x := range w {
				co := im.COffset(b.Min.X+x, b.Min.Y+y)
				r, g, bl := color.YCbCrToRGB(im.Y[im.YOffset(b.Min.X+x, b.Min.Y+y)], im.Cb[co], im.Cr[co])
				dst.Pix[do], dst.Pix[do+1], dst.Pix[do+2], dst.Pix[do+3] = r, g, bl, 255
				do += 4
			}
		}
	default:
		for y := range h {
			do := y * dst.Stride
			for x := range w {
				c := color.NRGBAModel.Convert(src.At(b.Min.X+x, b.Min.Y+y)).(color.NRGBA)
				dst.Pix[do], dst.Pix[do+1], dst.Pix[do+2], dst.Pix[do+3] = c.R, c.G, c.B, c.A
				do += 4
			}
		}
	}
	return dst
}

// resizeBilinear scales src to w x h using precomputed fixed-point coordinates directly over Pix.
func resizeBilinear(srcImg image.Image, w, h int) *image.NRGBA {
	src := toNRGBA(srcImg)
	sb := src.Bounds()
	sw, sh := sb.Dx(), sb.Dy()
	dst := image.NewNRGBA(image.Rect(0, 0, w, h))
	if sw <= 1 || sh <= 1 {
		so := src.PixOffset(sb.Min.X, sb.Min.Y)
		for y := range h {
			for x := range w {
				copy(dst.Pix[y*dst.Stride+x*4:y*dst.Stride+x*4+4], src.Pix[so:so+4])
			}
		}
		return dst
	}
	const fracBits, fracOne = 12, 1 << 12
	x0s, x1s, wxs := make([]int, w), make([]int, w), make([]uint32, w)
	for x := range w {
		fx := float64(x) * float64(sw-1) / float64(max(1, w-1))
		x0 := int(fx)
		x0s[x], x1s[x] = (sb.Min.X+x0-src.Rect.Min.X)*4, (sb.Min.X+min(x0+1, sw-1)-src.Rect.Min.X)*4
		wxs[x] = uint32((fx-float64(x0))*fracOne + 0.5)
	}
	sp, dp := src.Pix, dst.Pix
	for y := range h {
		fy := float64(y) * float64(sh-1) / float64(max(1, h-1))
		y0 := int(fy)
		wy := uint32((fy-float64(y0))*fracOne + 0.5)
		iwy := fracOne - wy
		row0, row1, do := (sb.Min.Y+y0-src.Rect.Min.Y)*src.Stride, (sb.Min.Y+min(y0+1, sh-1)-src.Rect.Min.Y)*src.Stride, y*dst.Stride
		for x := range w {
			wx := wxs[x]
			iwx := fracOne - wx
			o00, o10, o01, o11 := row0+x0s[x], row0+x1s[x], row1+x0s[x], row1+x1s[x]
			for c := range 4 {
				top, bot := uint32(sp[o00+c])*iwx+uint32(sp[o10+c])*wx, uint32(sp[o01+c])*iwx+uint32(sp[o11+c])*wx
				dp[do+c] = uint8((top*iwy + bot*wy + (1 << (2*fracBits - 1))) >> (2 * fracBits))
			}
			do += 4
		}
	}
	return dst
}

func jpegOrientation(raw []byte) int {
	if len(raw) < 4 || raw[0] != 0xFF || raw[1] != 0xD8 {
		return 1
	}
	for i := 2; i+1 < len(raw) && raw[i] == 0xFF; {
		for i < len(raw) && raw[i] == 0xFF {
			i++
		}
		if i >= len(raw) || raw[i] == 0xD9 || raw[i] == 0xDA {
			return 1
		}
		m := raw[i]
		i++
		if m == 0x01 || (m >= 0xD0 && m <= 0xD8) {
			continue
		}
		if i+2 > len(raw) {
			return 1
		}
		n := int(raw[i])<<8 | int(raw[i+1])
		if n < 2 || i+n > len(raw) {
			return 1
		}
		if m == 0xE1 && n >= 8 && string(raw[i+2:i+8]) == "Exif\x00\x00" {
			if o := exifOrientation(raw[i+8 : i+n]); o != 0 {
				return o
			}
		}
		i += n
	}
	return 1
}

func exifOrientation(t []byte) int {
	if len(t) < 8 {
		return 0
	}
	var bo binary.ByteOrder = binary.LittleEndian
	if string(t[:2]) == "MM" {
		bo = binary.BigEndian
	} else if string(t[:2]) != "II" {
		return 0
	}
	if bo.Uint16(t[2:4]) != 42 {
		return 0
	}
	off := int(bo.Uint32(t[4:8]))
	if off < 8 || off > len(t)-2 {
		return 0
	}
	for count, p := int(bo.Uint16(t[off:off+2])), off+2; count > 0 && p <= len(t)-12; count, p = count-1, p+12 {
		if bo.Uint16(t[p:p+2]) == 0x0112 && bo.Uint16(t[p+2:p+4]) == 3 && bo.Uint32(t[p+4:p+8]) == 1 {
			if v := int(bo.Uint16(t[p+8 : p+10])); v >= 1 && v <= 8 {
				return v
			}
			return 0
		}
	}
	return 0
}

func applyOrientation(srcImg image.Image, o int) image.Image {
	if o <= 1 || o > 8 {
		return srcImg
	}
	src := toNRGBA(srcImg)
	b := src.Bounds()
	w, h := b.Dx(), b.Dy()
	dw, dh := w, h
	if o >= 5 {
		dw, dh = h, w
	}
	dst := image.NewNRGBA(image.Rect(0, 0, dw, dh))
	coords := [9]func(x, y int) (int, int){
		2: func(x, y int) (int, int) { return w - 1 - x, y },
		3: func(x, y int) (int, int) { return w - 1 - x, h - 1 - y },
		4: func(x, y int) (int, int) { return x, h - 1 - y },
		5: func(x, y int) (int, int) { return y, x },
		6: func(x, y int) (int, int) { return h - 1 - y, x },
		7: func(x, y int) (int, int) { return h - 1 - y, w - 1 - x },
		8: func(x, y int) (int, int) { return y, w - 1 - x },
	}[o]
	for y := range h {
		so := src.PixOffset(b.Min.X, b.Min.Y+y)
		for x := range w {
			dx, dy := coords(x, y)
			do := dy*dst.Stride + dx*4
			copy(dst.Pix[do:do+4], src.Pix[so:so+4])
			so += 4
		}
	}
	return dst
}
