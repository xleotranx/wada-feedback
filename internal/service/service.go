// Package service holds the business rules. Handlers call it; it calls the store.
package service

import (
	"context"
	"database/sql"
	"errors"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
	"unicode"
	"unicode/utf8"

	"wada-feedback/internal/mail"
	"wada-feedback/internal/store"
	"wada-feedback/internal/webhook"
)

// FreeAdminSeats is how many admins the hosted free plan includes.
const FreeAdminSeats = 3

type Options struct {
	BaseURL             string
	SiteName            string
	AdminEmail          string
	SessionSecret       string
	UploadsDir          string
	Webhook             webhook.Sender
	WebhookURL          string
	WebhookSecret       string
	WebhookAllowPrivate bool
	StorageQuotaBytes   int64 // 0 = unlimited
	Plan                string
	UpgradeURL          string
}

type Service struct {
	store      *store.Store
	mail       mail.Mailer
	opts       Options
	log        *slog.Logger
	plan       string
	adminLimit int
	Now        func() time.Time // overridable in tests

	// site_settings is read on nearly every request (private-board gate, site
	// name, webhook config). Keep one immutable snapshot, refreshed by writes.
	settingsMu sync.Mutex
	settings   map[string]string

	// Bounds aggregate image-decoder memory across concurrent uploads.
	decodeSem chan struct{}
	// Serializes the storage-quota check and insert so concurrent uploads
	// cannot both pass it.
	uploadMu sync.Mutex
}

func New(st *store.Store, m mail.Mailer, opts Options, log *slog.Logger) *Service {
	if opts.SessionSecret == "" {
		// Per-process secret: a public fallback would make unsubscribe tokens forgeable.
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

// detach keeps post-commit side effects (mail, notifications) running when the
// request is canceled by a client disconnect or the handler timeout.
func detach(ctx context.Context) (context.Context, context.CancelFunc) {
	return context.WithTimeout(context.WithoutCancel(ctx), 15*time.Second)
}

func (s *Service) emitWebhook(ctx context.Context, eventType, postURL, text string, post *webhook.PostPayload, comment *webhook.CommentPayload) {
	if s.opts.Webhook == nil {
		return
	}
	targetURL, secret := s.webhookConfig(ctx)
	if targetURL == "" {
		return
	}
	ev := webhook.Event{
		Type:      eventType,
		SiteName:  s.SiteNameCtx(ctx),
		Timestamp: s.Now().UTC().Format(time.RFC3339),
		URL:       postURL,
		Text:      text,
		Post:      post,
		Comment:   comment,
	}
	_ = s.opts.Webhook.Send(ctx, targetURL, secret, ev)
}

// ---- errors ----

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

// Error is a typed, user-safe error. Handlers map Kind to an HTTP status.
type Error struct {
	Kind    Kind
	Code    string
	Message string
}

func (e *Error) Error() string { return e.Code + ": " + e.Message }

func newErr(k Kind, code, msg string) *Error { return &Error{Kind: k, Code: code, Message: msg} }

var (
	ErrUnauthorized       = newErr(KindUnauthorized, "unauthorized", "Please sign in first.")
	ErrForbidden          = newErr(KindForbidden, "forbidden", "You can't do that.")
	ErrPostNotFound       = newErr(KindNotFound, "post_not_found", "We couldn't find that idea.")
	ErrCommentGone        = newErr(KindNotFound, "comment_not_found", "We couldn't find that comment.")
	ErrAttachmentNotFound = newErr(KindNotFound, "attachment_not_found", "We couldn't find that image.")
	ErrCategoryNotFound   = newErr(KindNotFound, "category_not_found", "We couldn't find that category.")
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
	ErrInvalidCode        = newErr(KindInvalid, "invalid_code", "That code is wrong or has expired. Check the latest email, or use the link in it.")
	ErrCodeLocked         = newErr(KindRateLimited, "code_locked", "Too many wrong codes. Use the link in the email instead.")
	ErrInvalidUnsub       = newErr(KindInvalid, "invalid_unsubscribe", "This unsubscribe link is not valid.")
	ErrTooManyPosts       = newErr(KindRateLimited, "too_many_posts", "You've shared a lot of ideas recently. Please try again later.")
)

func invalid(code, msg string) *Error { return newErr(KindInvalid, code, msg) }

func isNoRows(err error) bool { return errors.Is(err, sql.ErrNoRows) }

// ---- shared DTOs (encoded as JSON by the HTTP layer) ----

// Status is a status slug. The five defaults use the same slug as their kind,
// so old board URLs (?status=planned) keep working after custom statuses exist.
type Status string

const (
	StatusOpen       Status = "open"
	StatusPlanned    Status = "planned"
	StatusInProgress Status = "in_progress"
	StatusDone       Status = "done"
	StatusDeclined   Status = "declined"
)

// StatusKind is the fixed behavior behind a status. Admins may rename a status
// or add another one to a kind, but never move it between kinds.
type StatusKind string

const (
	KindOpen       StatusKind = "open"
	KindPlanned    StatusKind = "planned"
	KindInProgress StatusKind = "in_progress"
	KindDone       StatusKind = "done"
	KindDeclined   StatusKind = "declined"
)

func (k StatusKind) Valid() bool {
	switch k {
	case KindOpen, KindPlanned, KindInProgress, KindDone, KindDeclined:
		return true
	}
	return false
}

// Closed posts lock voting and commenting.
func (k StatusKind) Closed() bool { return k == KindDone || k == KindDeclined }

type User struct {
	ID      int64  `json:"id"`
	Email   string `json:"email"`
	Name    string `json:"name"`
	IsAdmin bool   `json:"isAdmin"`
	Notify  bool   `json:"notify"` // receives status-change email
	Lang    string `json:"lang"`   // "en" or "vi": UI persistence and email language

	// TokenScope is "read" or "write" when the request used an API token, "" for a session.
	TokenScope string `json:"-"`
}

func (u *User) Admin() bool { return u != nil && u.IsAdmin }

type Author struct {
	ID      int64  `json:"id"`
	Name    string `json:"name"`
	IsAdmin bool   `json:"isAdmin,omitempty"`
}

// ---- helpers ----

func displayName(name string) string {
	if name == "" {
		return "Anonymous"
	}
	return name
}

func unix(t int64) time.Time { return time.Unix(t, 0).UTC() }

// cleanText trims, normalizes newlines and strips control characters (except \n and \t).
func cleanText(s string) string {
	s = strings.ReplaceAll(s, "\r\n", "\n")
	s = strings.Map(func(r rune) rune {
		if r == '\n' || r == '\t' {
			return r
		}
		if unicode.IsControl(r) {
			return -1
		}
		return r
	}, s)
	return strings.TrimSpace(s)
}

// cleanLine is cleanText for single-line fields: whitespace runs collapse to one space.
func cleanLine(s string) string {
	return strings.Join(strings.Fields(cleanText(s)), " ")
}

func runeLen(s string) int { return utf8.RuneCountInString(s) }

// Slug makes a cosmetic URL slug from a title ("Dark mode!" -> "dark-mode").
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
