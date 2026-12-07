package service

import (
	"context"
	"fmt"
	"net/url"
	"strconv"
	"strings"
	"time"

	"wada-feedback/internal/store/db"
	"wada-feedback/internal/webhook"
)

const (
	settingSiteName            = "site_name"
	settingHeroTitle           = "hero_title"
	settingHeroLead            = "hero_lead"
	settingWebhookURL          = "webhook_url"
	settingWebhookSecret       = "webhook_secret"
	settingNotifyAdminsNewPost = "notify_admins_new_post"
	settingPrivateBoard        = "private_board"
	settingAllowedDomains      = "allowed_domains"
	settingEmbedOrigins        = "embed_origins"
	settingVersion             = "settings_version"
)

type PublicSite struct {
	SiteName     string      `json:"siteName"`
	HeroTitle    string      `json:"heroTitle,omitempty"`
	HeroLead     string      `json:"heroLead,omitempty"`
	PrivateBoard bool        `json:"privateBoard"`
	AccentColor  string      `json:"accentColor,omitempty"`
	LogoURL      string      `json:"logoUrl,omitempty"`
	Categories   []Category  `json:"categories"`
	Statuses     []StatusDef `json:"statuses"`
}

type AdminSettings struct {
	SiteName            string `json:"siteName"`
	HeroTitle           string `json:"heroTitle"`
	HeroLead            string `json:"heroLead"`
	WebhookURL          string `json:"webhookUrl"`
	WebhookSecretSet    bool   `json:"webhookSecretSet"`
	NotifyAdminsNewPost bool   `json:"notifyAdminsNewPost"`
	PrivateBoard        bool   `json:"privateBoard"`
	AllowedDomains      string `json:"allowedDomains"`
	EmbedOrigins        string `json:"embedOrigins"`
	Version             string `json:"version"`
	Plan                string `json:"plan"`
	AdminLimit          int    `json:"adminLimit"`
	UpgradeURL          string `json:"upgradeUrl,omitempty"`
	MailFailed          int64  `json:"mailFailed"`
	WeeklyDigest        bool   `json:"weeklyDigest"`
	AccentColor         string `json:"accentColor"`
	LogoURL             string `json:"logoUrl"`
}

type UpdateSettingsInput struct {
	SiteName            *string `json:"siteName"`
	HeroTitle           *string `json:"heroTitle"`
	HeroLead            *string `json:"heroLead"`
	WebhookURL          *string `json:"webhookUrl"`
	WebhookSecret       *string `json:"webhookSecret"`
	NotifyAdminsNewPost *bool   `json:"notifyAdminsNewPost"`
	PrivateBoard        *bool   `json:"privateBoard"`
	AllowedDomains      *string `json:"allowedDomains"`
	EmbedOrigins        *string `json:"embedOrigins"`
	WeeklyDigest        *bool   `json:"weeklyDigest"`
	AccentColor         *string `json:"accentColor"`
	Version             string  `json:"version"`
}

func (s *Service) settingsMap(ctx context.Context) map[string]string {
	s.settingsMu.Lock()
	defer s.settingsMu.Unlock()
	if s.settings != nil {
		return s.settings
	}
	rows, err := s.store.ListSettings(ctx)
	if err != nil {
		// Even an empty settings table yields a non-nil map, so nil always means
		// "could not read", which access checks treat as closed.
		s.log.Error("list settings", "err", err)
		return nil
	}
	m := make(map[string]string, len(rows))
	for _, r := range rows {
		m[r.Key] = r.Value
	}
	s.settings = m
	return m
}

// invalidateSettings drops the cached copy; the next read reloads it. Call
// after a committed settings write so the same process sees the change.
func (s *Service) invalidateSettings() {
	s.settingsMu.Lock()
	s.settings = nil
	s.settingsMu.Unlock()
}

func (s *Service) SiteNameCtx(ctx context.Context) string {
	if v := strings.TrimSpace(s.settingsMap(ctx)[settingSiteName]); v != "" {
		return v
	}
	return s.opts.SiteName
}

func (s *Service) IsPrivateBoard(ctx context.Context) bool {
	m := s.settingsMap(ctx)
	return m == nil || m[settingPrivateBoard] == "1"
}

func (s *Service) EmbedOrigins(ctx context.Context) string {
	return strings.TrimSpace(s.settingsMap(ctx)[settingEmbedOrigins])
}

func (s *Service) allowedDomains(ctx context.Context) []string {
	m := s.settingsMap(ctx)
	if m == nil {
		return []string{"\x00settings-unavailable"} // matches no email domain
	}
	raw := strings.TrimSpace(m[settingAllowedDomains])
	if raw == "" {
		return nil
	}
	var out []string
	for _, part := range strings.Split(raw, ",") {
		if d := strings.ToLower(strings.TrimSpace(part)); d != "" {
			out = append(out, strings.TrimPrefix(d, "@"))
		}
	}
	return out
}

func (s *Service) webhookConfig(ctx context.Context) (string, string) {
	m := s.settingsMap(ctx)
	targetURL := s.opts.WebhookURL
	if v, ok := m[settingWebhookURL]; ok {
		targetURL = strings.TrimSpace(v)
	}
	secret := s.opts.WebhookSecret
	if v, ok := m[settingWebhookSecret]; ok {
		secret = v
	}
	return targetURL, secret
}

func (s *Service) notifyAdminsEnabled(ctx context.Context) bool {
	if v, ok := s.settingsMap(ctx)[settingNotifyAdminsNewPost]; ok {
		return v != "0"
	}
	return true
}

func (s *Service) GetPublicSite(ctx context.Context, viewer *User) (*PublicSite, error) {
	m := s.settingsMap(ctx)
	siteName := strings.TrimSpace(m[settingSiteName])
	if siteName == "" {
		siteName = s.opts.SiteName
	}
	priv := s.IsPrivateBoard(ctx)
	cats := []Category{}
	statuses := []StatusDef{}
	if !priv || viewer != nil {
		var err error
		if cats, err = s.ListCategories(ctx); err != nil {
			return nil, err
		}
		if statuses, err = s.ListStatuses(ctx); err != nil {
			return nil, err
		}
	}
	return &PublicSite{
		SiteName:     siteName,
		HeroTitle:    m[settingHeroTitle],
		HeroLead:     m[settingHeroLead],
		PrivateBoard: priv,
		AccentColor:  m[settingAccentColor],
		LogoURL:      s.logoURL(m),
		Categories:   cats,
		Statuses:     statuses,
	}, nil
}

func (s *Service) GetAdminSettings(ctx context.Context, admin *User) (*AdminSettings, error) {
	if !admin.Admin() {
		return nil, ErrForbidden
	}
	m := s.settingsMap(ctx)
	siteName := strings.TrimSpace(m[settingSiteName])
	if siteName == "" {
		siteName = s.opts.SiteName
	}
	whURL, whSecret := s.webhookConfig(ctx)
	notify := true
	if v, ok := m[settingNotifyAdminsNewPost]; ok {
		notify = v != "0"
	}
	version := m[settingVersion]
	if version == "" {
		version = "0"
	}
	var mailFailed int64
	if counter, ok := s.mail.(interface {
		Failed(context.Context) (int64, error)
	}); ok {
		if n, err := counter.Failed(ctx); err == nil {
			mailFailed = n
		}
	}
	return &AdminSettings{
		SiteName:            siteName,
		HeroTitle:           m[settingHeroTitle],
		HeroLead:            m[settingHeroLead],
		WebhookURL:          whURL,
		WebhookSecretSet:    whSecret != "",
		NotifyAdminsNewPost: notify,
		PrivateBoard:        m[settingPrivateBoard] == "1",
		AllowedDomains:      m[settingAllowedDomains],
		EmbedOrigins:        m[settingEmbedOrigins],
		Version:             version,
		Plan:                s.plan,
		AdminLimit:          s.adminLimit,
		UpgradeURL:          s.opts.UpgradeURL,
		MailFailed:          mailFailed,
		WeeklyDigest:        m[settingWeeklyDigest] == "1",
		AccentColor:         m[settingAccentColor],
		LogoURL:             s.logoURL(m),
	}, nil
}

func (s *Service) UpdateAdminSettings(ctx context.Context, admin *User, in UpdateSettingsInput) (*AdminSettings, error) {
	if !admin.Admin() {
		return nil, ErrForbidden
	}
	updates := map[string]string{}
	if in.SiteName != nil {
		v := cleanLine(*in.SiteName)
		if runeLen(v) < 1 || runeLen(v) > 60 {
			return nil, invalid("invalid_setting", "Site name must be between 1 and 60 characters.")
		}
		updates[settingSiteName] = v
	}
	if in.HeroTitle != nil {
		v := cleanLine(*in.HeroTitle)
		if runeLen(v) > 120 {
			return nil, invalid("invalid_setting", "Heading must be under 120 characters.")
		}
		updates[settingHeroTitle] = v
	}
	if in.HeroLead != nil {
		v := cleanLine(*in.HeroLead)
		if runeLen(v) > 240 {
			return nil, invalid("invalid_setting", "Subtitle must be under 240 characters.")
		}
		updates[settingHeroLead] = v
	}
	if in.WebhookURL != nil {
		v := strings.TrimSpace(*in.WebhookURL)
		if err := webhook.ValidateURL(v); err != nil {
			return nil, invalid("invalid_webhook_url", "Webhook URL must start with http:// or https://.")
		}
		updates[settingWebhookURL] = v
	}
	if in.WebhookSecret != nil {
		updates[settingWebhookSecret] = strings.TrimSpace(*in.WebhookSecret)
	}
	if in.NotifyAdminsNewPost != nil {
		if *in.NotifyAdminsNewPost {
			updates[settingNotifyAdminsNewPost] = "1"
		} else {
			updates[settingNotifyAdminsNewPost] = "0"
		}
	}
	if in.PrivateBoard != nil {
		if *in.PrivateBoard {
			updates[settingPrivateBoard] = "1"
		} else {
			updates[settingPrivateBoard] = "0"
		}
	}
	if in.AccentColor != nil {
		v, err := normalizeAccent(*in.AccentColor)
		if err != nil {
			return nil, err
		}
		updates[settingAccentColor] = v
	}
	if in.WeeklyDigest != nil {
		if *in.WeeklyDigest {
			updates[settingWeeklyDigest] = "1"
		} else {
			updates[settingWeeklyDigest] = "0"
			// Turning it back on later restarts the clock instead of firing at once.
			updates[settingDigestLastSent] = "0"
		}
	}
	if in.AllowedDomains != nil {
		v, err := normalizeDomainList(*in.AllowedDomains)
		if err != nil {
			return nil, err
		}
		updates[settingAllowedDomains] = v
	}
	if in.EmbedOrigins != nil {
		v, err := validateEmbedOrigins(*in.EmbedOrigins)
		if err != nil {
			return nil, err
		}
		updates[settingEmbedOrigins] = v
	}

	if err := s.store.Tx(ctx, func(q *db.Queries) error {
		rows, err := q.ListSettings(ctx)
		if err != nil {
			return err
		}
		current := make(map[string]string, len(rows))
		for _, r := range rows {
			current[r.Key] = r.Value
		}
		currentVersion := current[settingVersion]
		if currentVersion == "" {
			currentVersion = "0"
		}
		if in.Version != "" && currentVersion != in.Version {
			return ErrSettingsChanged
		}
		n, _ := strconv.ParseInt(currentVersion, 10, 64)
		updates[settingVersion] = strconv.FormatInt(n+1, 10)
		for k, v := range updates {
			if err := q.UpsertSetting(ctx, db.UpsertSettingParams{Key: k, Value: v}); err != nil {
				return err
			}
		}
		return nil
	}); err != nil {
		return nil, err
	}
	s.invalidateSettings()
	return s.GetAdminSettings(ctx, admin)
}

func (s *Service) TestWebhook(ctx context.Context, admin *User) error {
	if !admin.Admin() {
		return ErrForbidden
	}
	targetURL, secret := s.webhookConfig(ctx)
	if targetURL == "" {
		return invalid("invalid_webhook_url", "Save a webhook URL first.")
	}
	ev := webhook.Event{
		Type:      "webhook.test",
		SiteName:  s.SiteNameCtx(ctx),
		Timestamp: s.Now().UTC().Format(time.RFC3339),
		URL:       s.opts.BaseURL,
		Text:      fmt.Sprintf("[%s] Test webhook from %s", s.SiteNameCtx(ctx), displayName(admin.Name)),
	}
	var sender webhook.Sender = webhook.NewHTTP(s.opts.WebhookAllowPrivate)
	if s.opts.Webhook != nil {
		if _, isAsync := s.opts.Webhook.(*webhook.Async); !isAsync {
			sender = s.opts.Webhook
		}
	}
	err := sender.Send(ctx, targetURL, secret, ev)
	if a, ok := s.opts.Webhook.(*webhook.Async); ok {
		a.Note(targetURL, ev, err)
	}
	if err != nil {
		return newErr(KindInvalid, "webhook_failed", "Webhook test failed: "+err.Error())
	}
	return nil
}

func normalizeDomainList(raw string) (string, error) {
	if strings.TrimSpace(raw) == "" {
		return "", nil
	}
	var out []string
	seen := map[string]bool{}
	for _, part := range strings.Split(raw, ",") {
		d := strings.ToLower(strings.TrimSpace(part))
		d = strings.TrimPrefix(d, "@")
		if d == "" {
			continue
		}
		if strings.ContainsAny(d, " \t\n;/?:@*") || !strings.Contains(d, ".") {
			return "", invalid("invalid_domain", "Enter comma-separated email domains like company.com.")
		}
		if !seen[d] {
			seen[d] = true
			out = append(out, d)
		}
	}
	return strings.Join(out, ", "), nil
}

func validateEmbedOrigins(raw string) (string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", nil
	}
	if raw == "*" {
		return "*", nil
	}
	var out []string
	seen := map[string]bool{}
	for _, part := range strings.FieldsFunc(raw, func(r rune) bool {
		return r == ',' || r == ' ' || r == '\t' || r == '\n' || r == '\r'
	}) {
		item := strings.TrimSpace(part)
		if item == "" {
			continue
		}
		u, err := url.Parse(item)
		if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || (u.Path != "" && u.Path != "/") || u.RawQuery != "" || strings.Contains(item, ";") {
			return "", invalid("invalid_embed_origins", "Embed origins must be * or comma-separated origins like https://app.example.com.")
		}
		// The origin is copied verbatim into frame-ancestors; quote-like host
		// characters would corrupt that CSP source list.
		if host := u.Hostname(); host == "" || strings.ContainsAny(host, "'\"`\\<>(){}|^") {
			return "", invalid("invalid_embed_origins", "Embed origins must be * or comma-separated origins like https://app.example.com.")
		}
		origin := u.Scheme + "://" + u.Host
		if !seen[origin] {
			seen[origin] = true
			out = append(out, origin)
		}
	}
	return strings.Join(out, " "), nil
}
