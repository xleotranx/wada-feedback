package service

import (
	"bytes"
	"context"
	"encoding/base64"
	"image"
	"image/png"
	"regexp"
	"strconv"
	"strings"

	"wada-feedback/internal/store/db"
)

const (
	settingAccentColor = "accent_color" // "#rrggbb"; empty = the built-in indigo
	settingLogoPNG     = "logo_png"     // base64 PNG, re-encoded on upload
	settingLogoVersion = "logo_version" // changes on each upload, for cache busting
	maxLogoUploadBytes = 2 << 20
	maxLogoDim         = 512
	maxLogoStoredBytes = 512 << 10
)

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

// logoURL is the public path of the uploaded logo, or "" when there is none.
func (s *Service) logoURL(m map[string]string) string {
	if m[settingLogoPNG] == "" {
		return ""
	}
	return "/api/site/logo?v=" + m[settingLogoVersion]
}

// SetLogo validates an uploaded image, scales it to fit 512px and stores it
// as PNG. Re-encoding drops anything but pixels, so the served file is inert.
func (s *Service) SetLogo(ctx context.Context, admin *User, raw []byte) (*AdminSettings, error) {
	if !admin.Admin() {
		return nil, ErrForbidden
	}
	if len(raw) == 0 || len(raw) > maxLogoUploadBytes {
		return nil, invalid("file_too_large", "Logos must be under 2 MB.")
	}
	cfg, format, err := image.DecodeConfig(bytes.NewReader(raw))
	if err != nil || (format != "png" && format != "jpeg" && format != "gif") {
		return nil, invalid("invalid_image", "Please upload a PNG, JPEG, or GIF image.")
	}
	if cfg.Width <= 0 || cfg.Height <= 0 || cfg.Width > maxDecodeDim || cfg.Height > maxDecodeDim ||
		int64(cfg.Width)*int64(cfg.Height) > maxDecodePixels {
		return nil, invalid("image_too_large", "Image dimensions are too large.")
	}
	s.decodeSem <- struct{}{}
	img, _, err := image.Decode(bytes.NewReader(raw))
	<-s.decodeSem
	if err != nil {
		return nil, invalid("invalid_image", "We couldn't read that image file.")
	}
	if w, h := img.Bounds().Dx(), img.Bounds().Dy(); w > maxLogoDim || h > maxLogoDim {
		if w >= h {
			h, w = max(1, h*maxLogoDim/w), maxLogoDim
		} else {
			w, h = max(1, w*maxLogoDim/h), maxLogoDim
		}
		img = resizeBilinear(img, w, h)
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		return nil, err
	}
	if buf.Len() > maxLogoStoredBytes {
		return nil, invalid("image_too_large", "That logo is too detailed; try a simpler or smaller image.")
	}
	if err := s.setBrandingKeys(ctx, map[string]string{
		settingLogoPNG:     base64.StdEncoding.EncodeToString(buf.Bytes()),
		settingLogoVersion: strconv.FormatInt(s.Now().UnixNano(), 36),
	}); err != nil {
		return nil, err
	}
	return s.GetAdminSettings(ctx, admin)
}

// RemoveLogo goes back to the default mark.
func (s *Service) RemoveLogo(ctx context.Context, admin *User) (*AdminSettings, error) {
	if !admin.Admin() {
		return nil, ErrForbidden
	}
	if err := s.setBrandingKeys(ctx, map[string]string{settingLogoPNG: "", settingLogoVersion: ""}); err != nil {
		return nil, err
	}
	return s.GetAdminSettings(ctx, admin)
}

func (s *Service) setBrandingKeys(ctx context.Context, kv map[string]string) error {
	err := s.store.Tx(ctx, func(q *db.Queries) error {
		for k, v := range kv {
			if err := q.UpsertSetting(ctx, db.UpsertSettingParams{Key: k, Value: v}); err != nil {
				return err
			}
		}
		return nil
	})
	s.invalidateSettings()
	return err
}

// Logo returns the stored logo PNG, or nil when none is set.
func (s *Service) Logo(ctx context.Context) []byte {
	v := s.settingsMap(ctx)[settingLogoPNG]
	if v == "" {
		return nil
	}
	b, err := base64.StdEncoding.DecodeString(v)
	if err != nil {
		return nil
	}
	return b
}
