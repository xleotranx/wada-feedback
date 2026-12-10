// Package service holds the business rules. Handlers call it; it calls the store.
package service

import (
	"context"
	"database/sql"
	"errors"
	"log/slog"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode"
	"unicode/utf8"

	"wada-feedback/internal/mail"
	"wada-feedback/internal/store"
	"wada-feedback/internal/webhook"
)

const FreeAdminSeats = 3

type Options struct {
	BaseURL, SiteName, AdminEmail, SessionSecret, UploadsDir string
	Webhook                                                  webhook.Sender
	WebhookURL, WebhookSecret                                string
	WebhookAllowPrivate                                      bool
	StorageQuotaBytes                                        int64
	Plan, UpgradeURL                                         string
}

type readCache struct {
	mu      sync.RWMutex
	gen     uint64
	entries map[string]any
}

type Service struct {
	store             *store.Store
	mail              mail.Mailer
	opts              Options
	log               *slog.Logger
	plan              string
	adminLimit        int
	Now               func() time.Time
	settingsMu        sync.RWMutex
	settingsGen       uint64
	settings          map[string]string
	cache             readCache
	decodeSem         chan struct{}
	uploadMu          sync.Mutex
}

func New(st *store.Store, m mail.Mailer, opts Options, log *slog.Logger) *Service {
	if opts.SessionSecret == "" {
		opts.SessionSecret = newToken()
	}
	if opts.UploadsDir == "" {
		opts.UploadsDir = filepath.Join(os.TempDir(), "wada-feedback-uploads")
	}
	plan, adminLimit := opts.Plan, 0
	if plan == "" {
		plan = "standard"
	}
	if plan == "free" {
		adminLimit = FreeAdminSeats
	}
	return &Service{store: st, mail: m, opts: opts, log: log, plan: plan, adminLimit: adminLimit, Now: time.Now, decodeSem: make(chan struct{}, 2)}
}

// CacheGen returns a write generation counter that advances on every SQLite commit.
func (s *Service) CacheGen() uint64 { return s.store.WriteGen() }

func cachedGet[T any](s *Service, key string, load func() (T, error)) (T, error) {
	return cachedGetIf(s, key, func() (T, bool, error) {
		v, err := load()
		return v, err == nil, err
	})
}

func cachedGetIf[T any](s *Service, key string, load func() (T, bool, error)) (T, error) {
	gen := s.store.WriteGen()
	s.cache.mu.RLock()
	if s.cache.gen == gen && s.cache.entries != nil {
		if v, ok := s.cache.entries[key]; ok {
			s.cache.mu.RUnlock()
			return v.(T), nil
		}
	}
	s.cache.mu.RUnlock()
	val, save, err := load()
	if err == nil && save && gen == s.store.WriteGen() {
		s.cache.mu.Lock()
		if s.cache.gen != gen || s.cache.entries == nil {
			s.cache.gen, s.cache.entries = gen, make(map[string]any, 16)
		}
		if len(s.cache.entries) < 256 {
			s.cache.entries[key] = val
		}
		s.cache.mu.Unlock()
	}
	return val, err
}

func detach(ctx context.Context) (context.Context, context.CancelFunc) {
	return context.WithTimeout(context.WithoutCancel(ctx), 15*time.Second)
}

func (s *Service) emitWebhook(ctx context.Context, eventType, postURL, text string, post *webhook.PostPayload, comment *webhook.CommentPayload) {
	if s.opts.Webhook == nil {
		return
	}
	if targetURL, secret := s.webhookConfig(ctx); targetURL != "" {
		_ = s.opts.Webhook.Send(ctx, targetURL, secret, webhook.Event{
			Type: eventType, SiteName: s.SiteNameCtx(ctx), Timestamp: s.Now().UTC().Format(time.RFC3339),
			URL: postURL, Text: text, Post: post, Comment: comment,
		})
	}
}

type Kind int

const (
	KindInvalid Kind = iota + 1
	KindUnauthorized
	KindForbidden
	KindNotFound
	KindConflict
	KindRateLimited
	KindTooLarge
)

type Error struct {
	Kind        Kind
	Code        string
	Message     string
}

func (e *Error) Error() string             { return e.Code + ": " + e.Message }
func newErr(k Kind, code, msg string) *Error { return &Error{Kind: k, Code: code, Message: msg} }
func invalid(code, msg string) *Error      { return newErr(KindInvalid, code, msg) }
func isNoRows(err error) bool { return errors.Is(err, sql.ErrNoRows) }
func orNotFound(err, notFound error) error {
	if isNoRows(err) {
		return notFound
	}
	return err
}
func requireAdmin(u *User) error {
	if !u.Admin() {
		return ErrForbidden
	}
	return nil
}
func requireUser(u *User) error {
	if u == nil {
		return ErrUnauthorized
	}
	return nil
}
func (s *Service) userTx(ctx context.Context, u *User, fn func(*store.Queries) error) error {
	if err := requireUser(u); err != nil {
		return err
	}
	return s.store.Tx(ctx, fn)
}
func (s *Service) adminTx(ctx context.Context, admin *User, fn func(*store.Queries) error) error {
	if err := requireAdmin(admin); err != nil {
		return err
	}
	return s.store.Tx(ctx, fn)
}

func mapSlice[A, B any](in []A, fn func(A) B) []B {
	out := make([]B, len(in))
	for i, v := range in {
		out[i] = fn(v)
	}
	return out
}

func uniqueSlug(base, fallback string, exists func(string) (bool, error)) (string, error) {
	if base == "" {
		base = fallback
	}
	slug := base
	for suffix := 2; ; suffix++ {
		ok, err := exists(slug)
		if err != nil {
			return "", err
		}
		if !ok {
			return slug, nil
		}
		slug = base + "-" + strconv.Itoa(suffix)
	}
}

var (
	ErrUnauthorized       = newErr(KindUnauthorized, "unauthorized", "Please sign in first.")
	ErrForbidden          = newErr(KindForbidden, "forbidden", "You can't do that.")
	ErrPostNotFound       = newErr(KindNotFound, "post_not_found", "We couldn't find that idea.")
	ErrCommentGone        = newErr(KindNotFound, "comment_not_found", "We couldn't find that comment.")
	ErrAttachmentNotFound = newErr(KindNotFound, "attachment_not_found", "We couldn't find that image.")
	ErrCategoryNotFound   = newErr(KindNotFound, "category_not_found", "We couldn't find that category.")
	ErrCategoryExists     = newErr(KindConflict, "category_exists", "A topic with that name already exists.")
	ErrStatusNotFound     = newErr(KindNotFound, "status_not_found", "We couldn't find that status.")
	ErrUserNotFound       = newErr(KindNotFound, "user_not_found", "We couldn't find that user.")
	ErrStatusExists       = newErr(KindConflict, "status_exists", "A status with that name already exists.")
	ErrLastStatusKind     = newErr(KindConflict, "status_last_kind", "Each stage needs at least one status.")
	ErrLastAdmin          = newErr(KindConflict, "last_admin", "At least one admin must remain.")
	ErrBootstrapAdmin     = newErr(KindConflict, "bootstrap_admin", "This admin is set by ADMIN_EMAIL. Remove the address from the environment and restart before demoting.")
	ErrAdminLimit         = newErr(KindConflict, "admin_limit", "This plan's admin seats are full. Upgrade to add more.")
	ErrPostMerged         = newErr(KindConflict, "post_merged", "This idea was merged into another one.")
	ErrPostChanged        = newErr(KindConflict, "post_changed", "Someone changed this idea. Reload and try again.")
	ErrSettingsChanged    = newErr(KindConflict, "settings_changed", "Another admin saved settings. Reload and try again.")
	ErrPostNotDone        = newErr(KindConflict, "post_not_done", "Only shipped ideas can be added to the changelog.")
	ErrPostHasMerged      = newErr(KindConflict, "post_has_merged", "This idea has merged duplicates. Ask an admin to delete it.")
	ErrPostClosed         = newErr(KindConflict, "post_closed", "This idea is closed, so voting and comments are locked.")
	ErrNotEditable        = newErr(KindForbidden, "post_not_editable", "Ideas can only be changed by their author while they're open.")
	ErrInvalidLink        = newErr(KindInvalid, "invalid_link", "This sign-in link is invalid or has expired. Please request a new one.")
	ErrCommentEditClosed  = newErr(KindInvalid, "comment_edit_closed", "Comments can only be edited for 15 minutes after posting.")
	ErrInvalidAPIToken    = newErr(KindUnauthorized, "invalid_token", "This API token is invalid or has been revoked.")
	ErrTokenReadOnly      = newErr(KindForbidden, "token_read_only", "This API token can only read. Create a read and write token to make changes.")
	ErrSessionRequired    = newErr(KindForbidden, "session_required", "This endpoint is only available in an admin browser session.")
	ErrInvalidCode        = newErr(KindInvalid, "invalid_code", "That code is wrong or has expired. Check the latest email, or use the link in it.")
	ErrCodeLocked         = newErr(KindRateLimited, "code_locked", "Too many wrong codes. Use the link in the email instead.")
	ErrInvalidUnsub       = newErr(KindInvalid, "invalid_unsubscribe", "This unsubscribe link is not valid.")
	ErrTooManyPosts       = newErr(KindRateLimited, "too_many_posts", "You've shared a lot of ideas recently. Please try again later.")
)

type Status string

const (
	StatusOpen       Status = "open"
	StatusPlanned    Status = "planned"
	StatusInProgress Status = "in_progress"
	StatusDone       Status = "done"
	StatusDeclined   Status = "declined"
)

type StatusKind string

const (
	KindOpen       StatusKind = "open"
	KindPlanned    StatusKind = "planned"
	KindInProgress StatusKind = "in_progress"
	KindDone       StatusKind = "done"
	KindDeclined   StatusKind = "declined"
)

func (k StatusKind) Valid() bool {
	return k == KindOpen || k == KindPlanned || k == KindInProgress || k == KindDone || k == KindDeclined
}
func (k StatusKind) Closed() bool { return k == KindDone || k == KindDeclined }

type User struct {
	ID         int64  `json:"id"`
	Email      string `json:"email"`
	Name       string `json:"name"`
	IsAdmin    bool   `json:"isAdmin"`
	Notify     bool   `json:"notify"`
	Lang       string `json:"lang"`
	TokenScope string `json:"-"`
}

func (u *User) Admin() bool { return u != nil && u.IsAdmin }

type Author struct {
	ID      int64  `json:"id"`
	Name    string `json:"name"`
	IsAdmin bool   `json:"isAdmin,omitempty"`
}

func displayName(name string) string {
	if name == "" {
		return "Anonymous"
	}
	return name
}
func unix(t int64) time.Time { return time.Unix(t, 0).UTC() }

func cleanText(s string) string {
	s = strings.ReplaceAll(s, "\r\n", "\n")
	s = strings.Map(func(r rune) rune {
		if r != '\n' && r != '\t' && unicode.IsControl(r) {
			return -1
		}
		return r
	}, s)
	return strings.TrimSpace(s)
}

func cleanLine(s string) string { return strings.Join(strings.Fields(cleanText(s)), " ") }
func runeLen(s string) int      { return utf8.RuneCountInString(s) }

func Slug(title string) string {
	var b strings.Builder
	dash := false
	for _, r := range strings.ToLower(title) {
		switch {
		case r < utf8.RuneSelf && (unicode.IsLetter(r) || unicode.IsDigit(r)):
			b.WriteRune(r)
			dash = false
		case !dash && b.Len() > 0:
			b.WriteByte('-')
			dash = true
		}
		if b.Len() >= 60 {
			break
		}
	}
	return strings.Trim(b.String(), "-")
}
