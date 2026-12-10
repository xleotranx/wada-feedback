package service

import (
	"context"
	"fmt"
	"net/url"
	"strconv"
	"strings"
	"time"

	"wada-feedback/internal/store"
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
	maxCategoryNameLen         = 40
	maxStatusNameLen           = 40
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
	gen := s.store.WriteGen()
	s.settingsMu.RLock()
	if s.settings != nil && s.settingsGen == gen {
		m := s.settings
		s.settingsMu.RUnlock()
		return m
	}
	s.settingsMu.RUnlock()

	s.settingsMu.Lock()
	defer s.settingsMu.Unlock()
	gen = s.store.WriteGen()
	if s.settings != nil && s.settingsGen == gen {
		return s.settings
	}
	m, err := s.store.ListSettings(ctx)
	if err != nil {
		s.log.Error("list settings", "err", err)
		return nil
	}
	s.settings, s.settingsGen = m, gen
	return m
}

func (s *Service) invalidateSettings() {
	s.settingsMu.Lock()
	s.settings = nil
	s.settingsMu.Unlock()
}

func (s *Service) siteNameFrom(m map[string]string) string {
	if v := strings.TrimSpace(m[settingSiteName]); v != "" {
		return v
	}
	return s.opts.SiteName
}

func (s *Service) SiteNameCtx(ctx context.Context) string  { return s.siteNameFrom(s.settingsMap(ctx)) }
func (s *Service) IsPrivateBoard(ctx context.Context) bool { m := s.settingsMap(ctx); return m == nil || m[settingPrivateBoard] == "1" }
func (s *Service) EmbedOrigins(ctx context.Context) string { return strings.TrimSpace(s.settingsMap(ctx)[settingEmbedOrigins]) }

func (s *Service) allowedDomains(ctx context.Context) []string {
	m := s.settingsMap(ctx)
	if m == nil {
		return []string{"\x00settings-unavailable"}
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
	targetURL, secret := s.opts.WebhookURL, s.opts.WebhookSecret
	if v, ok := m[settingWebhookURL]; ok {
		targetURL = strings.TrimSpace(v)
	}
	if v, ok := m[settingWebhookSecret]; ok {
		secret = v
	}
	return targetURL, secret
}

func (s *Service) notifyAdminsEnabled(ctx context.Context) bool {
	v, ok := s.settingsMap(ctx)[settingNotifyAdminsNewPost]
	return !ok || v != "0"
}

func (s *Service) GetPublicSite(ctx context.Context, viewer *User) (*PublicSite, error) {
	key := "site:anon"
	if viewer != nil {
		key = "site:auth"
	}
	return cachedGetIf(s, key, func() (*PublicSite, bool, error) {
		m := s.settingsMap(ctx)
		if m == nil {
			return &PublicSite{SiteName: s.opts.SiteName, PrivateBoard: true, Categories: []Category{}, Statuses: []StatusDef{}}, false, nil
		}
		priv, cats, statuses := m[settingPrivateBoard] == "1", []Category{}, []StatusDef{}
		if !priv || viewer != nil {
			var err error
			if cats, err = s.ListCategories(ctx); err != nil {
				return nil, false, err
			}
			if statuses, err = s.ListStatuses(ctx); err != nil {
				return nil, false, err
			}
		}
		return &PublicSite{
			SiteName: s.siteNameFrom(m), HeroTitle: m[settingHeroTitle], HeroLead: m[settingHeroLead],
			PrivateBoard: priv, AccentColor: m[settingAccentColor], LogoURL: s.logoURL(m), Categories: cats, Statuses: statuses,
		}, true, nil
	})
}

func (s *Service) GetAdminSettings(ctx context.Context, admin *User) (*AdminSettings, error) {
	if err := requireAdmin(admin); err != nil {
		return nil, err
	}
	m := s.settingsMap(ctx)
	whURL, whSecret := s.webhookConfig(ctx)
	version := m[settingVersion]
	if version == "" {
		version = "0"
	}
	var mailFailed int64
	if counter, ok := s.mail.(interface{ Failed(context.Context) (int64, error) }); ok {
		if n, err := counter.Failed(ctx); err == nil {
			mailFailed = n
		}
	}
	return &AdminSettings{
		SiteName: s.siteNameFrom(m), HeroTitle: m[settingHeroTitle], HeroLead: m[settingHeroLead],
		WebhookURL: whURL, WebhookSecretSet: whSecret != "",
		NotifyAdminsNewPost: s.notifyAdminsEnabled(ctx), PrivateBoard: m[settingPrivateBoard] == "1",
		AllowedDomains: m[settingAllowedDomains], EmbedOrigins: m[settingEmbedOrigins],
		Version: version, Plan: s.plan, AdminLimit: s.adminLimit, UpgradeURL: s.opts.UpgradeURL,
		MailFailed: mailFailed, WeeklyDigest: m[settingWeeklyDigest] == "1",
		AccentColor: m[settingAccentColor], LogoURL: s.logoURL(m),
	}, nil
}

func boolSetting(v bool) string {
	if v {
		return "1"
	}
	return "0"
}

func (s *Service) UpdateAdminSettings(ctx context.Context, admin *User, in UpdateSettingsInput) (*AdminSettings, error) {
	if err := requireAdmin(admin); err != nil {
		return nil, err
	}
	updates := map[string]string{}
	for _, tf := range []struct {
		key, val *string
		min, max int
		errMsg   string
	}{
		{ptrStr(settingSiteName), in.SiteName, 1, 60, "Site name must be between 1 and 60 characters."},
		{ptrStr(settingHeroTitle), in.HeroTitle, 0, 120, "Heading must be under 120 characters."},
		{ptrStr(settingHeroLead), in.HeroLead, 0, 240, "Subtitle must be under 240 characters."},
	} {
		if tf.val != nil {
			v := cleanLine(*tf.val)
			if runeLen(v) < tf.min || runeLen(v) > tf.max {
				return nil, invalid("invalid_setting", tf.errMsg)
			}
			updates[*tf.key] = v
		}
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
		updates[settingNotifyAdminsNewPost] = boolSetting(*in.NotifyAdminsNewPost)
	}
	if in.PrivateBoard != nil {
		updates[settingPrivateBoard] = boolSetting(*in.PrivateBoard)
	}
	if in.AccentColor != nil {
		v, err := normalizeAccent(*in.AccentColor)
		if err != nil {
			return nil, err
		}
		updates[settingAccentColor] = v
	}
	if in.WeeklyDigest != nil {
		updates[settingWeeklyDigest] = boolSetting(*in.WeeklyDigest)
		if !*in.WeeklyDigest {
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
	if err := s.store.Tx(ctx, func(q *store.Queries) error {
		current, err := q.ListSettings(ctx)
		if err != nil {
			return err
		}
		curVer := current[settingVersion]
		if curVer == "" {
			curVer = "0"
		}
		if in.Version != "" && curVer != in.Version {
			return ErrSettingsChanged
		}
		n, _ := strconv.ParseInt(curVer, 10, 64)
		updates[settingVersion] = strconv.FormatInt(n+1, 10)
		for k, v := range updates {
			if err := q.UpsertSetting(ctx, k, v); err != nil {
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

func ptrStr(s string) *string { return &s }

func (s *Service) TestWebhook(ctx context.Context, admin *User) error {
	if err := requireAdmin(admin); err != nil {
		return err
	}
	targetURL, secret := s.webhookConfig(ctx)
	if targetURL == "" {
		return invalid("invalid_webhook_url", "Save a webhook URL first.")
	}
	site := s.SiteNameCtx(ctx)
	ev := webhook.Event{
		Type: "webhook.test", SiteName: site, Timestamp: s.Now().UTC().Format(time.RFC3339),
		URL: s.opts.BaseURL, Text: fmt.Sprintf("[%s] Test webhook from %s", site, displayName(admin.Name)),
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
		d := strings.TrimPrefix(strings.ToLower(strings.TrimSpace(part)), "@")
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
	if raw == "" || raw == "*" {
		return raw, nil
	}
	var out []string
	seen := map[string]bool{}
	for _, part := range strings.FieldsFunc(raw, func(r rune) bool { return strings.ContainsRune(", \t\n\r", r) }) {
		u, err := url.Parse(part)
		if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || (u.Path != "" && u.Path != "/") ||
			u.RawQuery != "" || strings.Contains(part, ";") || u.Hostname() == "" || strings.ContainsAny(u.Hostname(), "'\"`\\<>(){}|^") {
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

// ---- categories ----

type Category struct {
	ID       int64  `json:"id"`
	Slug     string `json:"slug"`
	Name     string `json:"name"`
	Position int64  `json:"position"`
}

func toCategory(c store.Category) Category { return Category{ID: c.ID, Slug: c.Slug, Name: c.Name, Position: c.Position} }

func validateCategoryName(raw string) (string, error) {
	name := cleanLine(raw)
	if n := runeLen(name); n < 1 || n > maxCategoryNameLen {
		return "", invalid("invalid_category", fmt.Sprintf("Category name must be between 1 and %d characters.", maxCategoryNameLen))
	}
	return name, nil
}

func categoryNameTaken(rows []store.Category, name string, skipID int64) bool {
	for _, c := range rows {
		if c.ID != skipID && strings.EqualFold(name, c.Name) {
			return true
		}
	}
	return false
}

func (s *Service) ListCategories(ctx context.Context) ([]Category, error) {
	return cachedGet(s, "cats", func() ([]Category, error) {
		rows, err := s.store.ListCategories(ctx)
		if err != nil {
			return nil, err
		}
		return mapSlice(rows, toCategory), nil
	})
}

func (s *Service) CreateCategory(ctx context.Context, admin *User, name string) (*Category, error) {
	var err error
	if name, err = validateCategoryName(name); err != nil {
		return nil, err
	}
	var created store.Category
	if err := s.adminTx(ctx, admin, func(q *store.Queries) error {
		existing, err := q.ListCategories(ctx)
		if err != nil {
			return err
		}
		if categoryNameTaken(existing, name, 0) {
			return ErrCategoryExists
		}
		var pos int64
		for _, c := range existing {
			if c.Position >= pos {
				pos = c.Position + 1
			}
		}
		slug, err := uniqueSlug(Slug(name), "category", func(sl string) (bool, error) {
			_, err := q.GetCategoryBySlug(ctx, sl)
			if isNoRows(err) {
				return false, nil
			}
			return true, err
		})
		if err != nil {
			return err
		}
		created, err = q.CreateCategory(ctx, slug, name, pos)
		return err
	}); err != nil {
		return nil, err
	}
	cat := toCategory(created)
	return &cat, nil
}

func (s *Service) UpdateCategory(ctx context.Context, admin *User, id int64, name string, position *int64) (*Category, error) {
	var err error
	if name, err = validateCategoryName(name); err != nil {
		return nil, err
	}
	var updated store.Category
	if err := s.adminTx(ctx, admin, func(q *store.Queries) error {
		cur, err := q.GetCategory(ctx, id)
		if err != nil {
			return orNotFound(err, ErrCategoryNotFound)
		}
		rows, err := q.ListCategories(ctx)
		if err != nil {
			return err
		}
		if categoryNameTaken(rows, name, id) {
			return ErrCategoryExists
		}
		pos := cur.Position
		if position != nil {
			pos = *position
		}
		updated, err = q.UpdateCategory(ctx, cur.Slug, name, pos, id)
		return err
	}); err != nil {
		return nil, err
	}
	cat := toCategory(updated)
	return &cat, nil
}

func (s *Service) DeleteCategory(ctx context.Context, admin *User, id int64) error {
	return s.adminTx(ctx, admin, func(q *store.Queries) error {
		if _, err := q.GetCategory(ctx, id); err != nil {
			return orNotFound(err, ErrCategoryNotFound)
		}
		return q.DeleteCategory(ctx, id)
	})
}

// ---- statuses ----

type StatusDef struct {
	Slug      string     `json:"slug"`
	Name      string     `json:"name"`
	Kind      StatusKind `json:"kind"`
	Position  int64      `json:"position"`
	PostCount int64      `json:"postCount"`
}

func statusDisplayName(s store.Status) string {
	if s.Name != "" {
		return s.Name
	}
	return statusLabel(langEN, StatusKind(s.Kind))
}

func validateStatusName(raw string) (string, error) {
	name := cleanLine(raw)
	if n := runeLen(name); n < 1 || n > maxStatusNameLen {
		return "", invalid("invalid_status_name", fmt.Sprintf("Status name must be between 1 and %d characters.", maxStatusNameLen))
	}
	return name, nil
}

func statusNameTaken(rows []store.Status, name, skipSlug string) bool {
	for _, row := range rows {
		if row.Slug == skipSlug {
			continue
		}
		if strings.EqualFold(name, row.Slug) || (row.Name != "" && strings.EqualFold(name, row.Name)) {
			return true
		}
		kind := StatusKind(row.Kind)
		if row.Name == "" && (strings.EqualFold(name, statusLabel(langEN, kind)) || strings.EqualFold(name, statusLabel(langVI, kind))) {
			return true
		}
	}
	return false
}

func toStatusDef(s store.Status) StatusDef {
	return StatusDef{Slug: s.Slug, Name: s.Name, Kind: StatusKind(s.Kind), Position: s.Position, PostCount: s.PostCount}
}

func (s *Service) ListStatuses(ctx context.Context) ([]StatusDef, error) {
	return cachedGet(s, "statuses", func() ([]StatusDef, error) {
		rows, err := s.store.ListStatuses(ctx)
		if err != nil {
			return nil, err
		}
		return mapSlice(rows, toStatusDef), nil
	})
}

func (s *Service) CreateStatus(ctx context.Context, admin *User, name string, kind StatusKind) (*StatusDef, error) {
	var err error
	if err = requireAdmin(admin); err != nil {
		return nil, err
	}
	if name, err = validateStatusName(name); err != nil {
		return nil, err
	}
	if !kind.Valid() {
		return nil, invalid("invalid_status_kind", "Choose a valid status stage.")
	}
	var created store.Status
	if err := s.store.Tx(ctx, func(q *store.Queries) error {
		rows, err := q.ListStatuses(ctx)
		if err != nil {
			return err
		}
		if statusNameTaken(rows, name, "") {
			return ErrStatusExists
		}
		slug, err := uniqueSlug(Slug(name), "status", func(sl string) (bool, error) {
			_, err := q.GetStatus(ctx, sl)
			if isNoRows(err) {
				return false, nil
			}
			return true, err
		})
		if err != nil {
			return err
		}
		pos, err := q.NextStatusPosition(ctx, string(kind))
		if err != nil {
			return err
		}
		created, err = q.CreateStatus(ctx, slug, name, string(kind), pos)
		return err
	}); err != nil {
		return nil, err
	}
	def := toStatusDef(created)
	return &def, nil
}

func (s *Service) RenameStatus(ctx context.Context, admin *User, slug, name string) (*StatusDef, error) {
	var err error
	if err = requireAdmin(admin); err != nil {
		return nil, err
	}
	if name, err = validateStatusName(name); err != nil {
		return nil, err
	}
	var updated store.Status
	if err := s.store.Tx(ctx, func(q *store.Queries) error {
		if _, err := q.GetStatus(ctx, slug); err != nil {
			return orNotFound(err, ErrStatusNotFound)
		}
		rows, err := q.ListStatuses(ctx)
		if err != nil {
			return err
		}
		if statusNameTaken(rows, name, slug) {
			return ErrStatusExists
		}
		updated, err = q.RenameStatus(ctx, name, slug)
		return err
	}); err != nil {
		return nil, err
	}
	def := toStatusDef(updated)
	return &def, nil
}

func (s *Service) DeleteStatus(ctx context.Context, admin *User, slug, moveTo string) error {
	return s.adminTx(ctx, admin, func(q *store.Queries) error {
		source, err := q.GetStatus(ctx, slug)
		if err != nil {
			return orNotFound(err, ErrStatusNotFound)
		}
		if moveTo == slug {
			return invalid("status_move_kind", "Ideas must move to a different status of the same stage.")
		}
		if n, err := q.CountStatusesByKind(ctx, source.Kind); err != nil {
			return err
		} else if n <= 1 {
			return ErrLastStatusKind
		}
		if moveTo == "" {
			return invalid("status_move_required", "Choose a status to move the ideas to.")
		}
		target, err := q.GetStatus(ctx, moveTo)
		if err != nil {
			return orNotFound(err, ErrStatusNotFound)
		}
		if target.Kind != source.Kind {
			return invalid("status_move_kind", "Ideas must move to a different status of the same stage.")
		}
		if err := q.InsertStatusMoveEvents(ctx, admin.ID, source.Slug, source.Kind, target.Slug, target.Kind, s.Now().Unix()); err != nil {
			return err
		}
		if err := q.MoveStatusPosts(ctx, target.Kind, target.Slug, source.Slug); err != nil {
			return err
		}
		if err := q.MoveStatusNotifications(ctx, target.Slug, source.Slug); err != nil {
			return err
		}
		return q.DeleteStatus(ctx, source.Slug)
	})
}
