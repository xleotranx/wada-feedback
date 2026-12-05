package service

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"net/mail"
	"net/url"
	"strconv"
	"strings"
	"time"

	mailer "wada-feedback/internal/mail"
	"wada-feedback/internal/store/db"
)

const (
	LoginTokenTTL     = 15 * time.Minute
	SessionTTL        = 30 * 24 * time.Hour
	sessionRefreshAge = 24 * time.Hour // extend the sliding session at most once a day
	maxLinksPerEmail  = 3              // per LoginTokenTTL window
	maxNameLen        = 50
)

// newToken returns a random URL-safe token (32 bytes of entropy).
func newToken() string {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		panic(err) // crypto/rand never fails on supported platforms
	}
	return base64.RawURLEncoding.EncodeToString(b)
}

// hashToken stores only a keyed hash of tokens, never the raw value.
func (s *Service) hashToken(token string) string {
	m := hmac.New(sha256.New, []byte(s.opts.SessionSecret))
	m.Write([]byte(token))
	return hex.EncodeToString(m.Sum(nil))
}

func normalizeEmail(raw string) (string, error) {
	raw = strings.TrimSpace(raw)
	addr, err := mail.ParseAddress(raw)
	if err != nil || addr.Address != raw || len(raw) > 254 || !strings.Contains(raw[strings.LastIndex(raw, "@"):], ".") {
		return "", invalid("invalid_email", "Please enter a valid email address.")
	}
	return strings.ToLower(raw), nil
}

// SafeRedirect only allows same-site relative paths like "/p/42".
func SafeRedirect(p string) string {
	if !strings.HasPrefix(p, "/") || strings.HasPrefix(p, "//") || strings.HasPrefix(p, "/\\") || strings.HasPrefix(p, "/api/") {
		return "/"
	}
	return p
}

// RequestLink emails a one-time sign-in link in the language it was requested in.
// It deliberately returns nil for throttled requests so the response never reveals
// anything about the address.
func (s *Service) RequestLink(ctx context.Context, rawEmail, redirect, locale string) error {
	email, err := normalizeEmail(rawEmail)
	if err != nil {
		return err
	}
	if domains := s.allowedDomains(ctx); len(domains) > 0 && !s.isBootstrapAdmin(email) {
		isExistingAdmin := false
		if u, err := s.store.GetUserByEmail(ctx, email); err == nil && u.Role == "admin" {
			isExistingAdmin = true
		}
		if !isExistingAdmin {
			_, dom, _ := strings.Cut(email, "@")
			allowed := false
			for _, d := range domains {
				if strings.EqualFold(dom, d) {
					allowed = true
					break
				}
			}
			if !allowed {
				return newErr(KindForbidden, "domain_not_allowed", "Sign-in is restricted to approved email domains.")
			}
		}
	}
	l := parseLang(locale)
	now := s.Now()
	n, err := s.store.CountRecentLoginTokens(ctx, db.CountRecentLoginTokensParams{
		Email: email, Since: now.Add(-LoginTokenTTL).Unix(),
	})
	if err != nil {
		return err
	}
	if n >= maxLinksPerEmail {
		s.log.Warn("magic link throttled", "email", email)
		return nil
	}
	token := newToken()
	if err := s.store.CreateLoginToken(ctx, db.CreateLoginTokenParams{
		TokenHash: s.hashToken(token), Email: email, ExpiresAt: now.Add(LoginTokenTTL).Unix(), Lang: string(l),
	}); err != nil {
		return err
	}
	q := url.Values{"token": {token}}
	if r := SafeRedirect(redirect); r != "/" {
		q.Set("redirect", r)
	}
	link := s.opts.BaseURL + "/api/auth/verify?" + q.Encode()
	subject, body := signInEmail(l, s.SiteNameCtx(ctx), link)
	return s.mail.Send(ctx, mailer.Message{To: email, Subject: subject, Body: body})
}

func (s *Service) isBootstrapAdmin(email string) bool {
	if s.opts.AdminEmail == "" {
		return false
	}
	for _, part := range strings.Split(s.opts.AdminEmail, ",") {
		if e := strings.TrimSpace(part); e != "" && strings.EqualFold(email, e) {
			return true
		}
	}
	return false
}

// VerifyLink consumes a magic-link token and starts a session.
// It returns the raw session token (for the cookie) and whether the user is new.
func (s *Service) VerifyLink(ctx context.Context, token string) (sessionToken string, user *User, isNew bool, err error) {
	if token == "" {
		return "", nil, false, ErrInvalidLink
	}
	now := s.Now()
	err = s.store.Tx(ctx, func(q *db.Queries) error {
		tok, err := q.UseLoginToken(ctx, db.UseLoginTokenParams{
			TokenHash: s.hashToken(token), Now: nullInt(now.Unix()),
		})
		if isNoRows(err) {
			return ErrInvalidLink
		}
		if err != nil {
			return err
		}
		email := tok.Email
		isAdminEmail := s.isBootstrapAdmin(email)
		u, err := q.GetUserByEmail(ctx, email)
		switch {
		case isNoRows(err):
			role := "member"
			if isAdminEmail {
				ok, err := s.hasAdminSeat(ctx, q)
				if err != nil {
					return err
				}
				if ok {
					role = "admin"
				} else {
					s.log.Warn("bootstrap admin skipped: admin seats are full", "email", email)
				}
			}
			params := db.CreateUserParams{Email: email, Role: role, Lang: string(parseLang(tok.Lang))}
			if u, err = q.CreateUser(ctx, params); err != nil {
				return err
			}
			isNew = true
		case err != nil:
			return err
		case isAdminEmail && u.Role != "admin":
			ok, err := s.hasAdminSeat(ctx, q)
			if err != nil {
				return err
			}
			if !ok {
				s.log.Warn("bootstrap admin skipped: admin seats are full", "email", email)
				break
			}
			if err := q.SetUserRole(ctx, db.SetUserRoleParams{Role: "admin", ID: u.ID}); err != nil {
				return err
			}
			u.Role = "admin"
		}
		sessionToken = newToken()
		user = toUser(u)
		return q.CreateSession(ctx, db.CreateSessionParams{
			TokenHash: s.hashToken(sessionToken), UserID: u.ID, ExpiresAt: now.Add(SessionTTL).Unix(),
		})
	})
	if err != nil {
		return "", nil, false, err
	}
	return sessionToken, user, isNew, nil
}

// SessionUser resolves a session cookie. refreshed=true means the session was
// extended and the cookie should be re-sent with a new expiry.
func (s *Service) SessionUser(ctx context.Context, token string) (user *User, refreshed bool, err error) {
	if token == "" {
		return nil, false, nil
	}
	now := s.Now()
	hash := s.hashToken(token)
	row, err := s.store.GetSessionUser(ctx, db.GetSessionUserParams{TokenHash: hash, Now: now.Unix()})
	if isNoRows(err) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, err
	}
	u := &User{ID: row.ID, Email: row.Email, Name: row.Name, IsAdmin: row.Role == "admin", Notify: row.NotifyStatus != 0, Lang: row.Lang}
	if time.Unix(row.SessionExpiresAt, 0).Sub(now) < SessionTTL-sessionRefreshAge {
		if err := s.store.ExtendSession(ctx, db.ExtendSessionParams{
			ExpiresAt: now.Add(SessionTTL).Unix(), TokenHash: hash,
		}); err != nil {
			return nil, false, err
		}
		refreshed = true
	}
	return u, refreshed, nil
}

func (s *Service) Logout(ctx context.Context, token string) error {
	if token == "" {
		return nil
	}
	return s.store.DeleteSession(ctx, s.hashToken(token))
}

func (s *Service) SetNotify(ctx context.Context, u *User, notify bool) (*User, error) {
	var on int64
	if notify {
		on = 1
	}
	row, err := s.store.SetUserNotify(ctx, db.SetUserNotifyParams{NotifyStatus: on, ID: u.ID})
	if err != nil {
		return nil, err
	}
	return toUser(row), nil
}

// SetLang records the language this account reads the UI and its emails in.
func (s *Service) SetLang(ctx context.Context, u *User, locale string) (*User, error) {
	if !validLang(locale) {
		return nil, invalid("invalid_lang", "Unknown language.")
	}
	row, err := s.store.SetUserLang(ctx, db.SetUserLangParams{Lang: locale, ID: u.ID})
	if err != nil {
		return nil, err
	}
	return toUser(row), nil
}

// UnsubscribeToken is stable for a user's lifetime, so links in old emails keep working.
func (s *Service) UnsubscribeToken(id int64) string {
	return s.hashToken("unsubscribe:" + strconv.FormatInt(id, 10))
}

// Unsubscribe turns off status emails from a link in one of those emails.
func (s *Service) Unsubscribe(ctx context.Context, id int64, token string) error {
	if id <= 0 || !hmac.Equal([]byte(token), []byte(s.UnsubscribeToken(id))) {
		return ErrInvalidUnsub
	}
	_, err := s.store.SetUserNotify(ctx, db.SetUserNotifyParams{NotifyStatus: 0, ID: id})
	if isNoRows(err) {
		return ErrInvalidUnsub
	}
	return err
}

func (s *Service) UpdateName(ctx context.Context, u *User, name string) (*User, error) {
	name = cleanLine(name)
	if runeLen(name) > maxNameLen {
		return nil, invalid("invalid_name", fmt.Sprintf("Please keep your name under %d characters.", maxNameLen))
	}
	row, err := s.store.UpdateUserName(ctx, db.UpdateUserNameParams{Name: name, ID: u.ID})
	if err != nil {
		return nil, err
	}
	return toUser(row), nil
}

// Cleanup removes expired sessions, login tokens, and unattached images. Call periodically.
func (s *Service) Cleanup(ctx context.Context) error {
	now := s.Now().Unix()
	if err := s.store.DeleteExpiredSessions(ctx, now); err != nil {
		return err
	}
	if err := s.store.DeleteOldLoginTokens(ctx, now-int64(24*time.Hour/time.Second)); err != nil {
		return err
	}
	return s.cleanupOrphanAttachments(ctx)
}

func toUser(u db.User) *User {
	return &User{ID: u.ID, Email: u.Email, Name: u.Name, IsAdmin: u.Role == "admin", Notify: u.NotifyStatus != 0, Lang: u.Lang}
}

type AdminUser struct {
	ID        int64     `json:"id"`
	Email     string    `json:"email"`
	Name      string    `json:"name"`
	IsAdmin   bool      `json:"isAdmin"`
	CreatedAt time.Time `json:"createdAt"`
}

func (s *Service) ListUsers(ctx context.Context, admin *User) ([]AdminUser, error) {
	if !admin.Admin() {
		return nil, ErrForbidden
	}
	rows, err := s.store.ListUsers(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]AdminUser, len(rows))
	for i, r := range rows {
		out[i] = AdminUser{
			ID:        r.ID,
			Email:     r.Email,
			Name:      displayName(r.Name),
			IsAdmin:   r.Role == "admin",
			CreatedAt: unix(r.CreatedAt),
		}
	}
	return out, nil
}

// hasAdminSeat reports whether the plan allows another admin.
func (s *Service) hasAdminSeat(ctx context.Context, q *db.Queries) (bool, error) {
	if s.adminLimit == 0 {
		return true, nil
	}
	n, err := q.CountAdmins(ctx)
	if err != nil {
		return false, err
	}
	return n < int64(s.adminLimit), nil
}

func (s *Service) SetUserRole(ctx context.Context, admin *User, targetID int64, isAdmin bool) (*AdminUser, error) {
	if !admin.Admin() {
		return nil, ErrForbidden
	}
	var updated db.User
	err := s.store.Tx(ctx, func(q *db.Queries) error {
		u, err := q.GetUserByID(ctx, targetID)
		if isNoRows(err) {
			return ErrUserNotFound
		}
		if err != nil {
			return err
		}
		if isAdmin && u.Role != "admin" {
			ok, err := s.hasAdminSeat(ctx, q)
			if err != nil {
				return err
			}
			if !ok {
				return ErrAdminLimit
			}
		}
		role := "member"
		if isAdmin {
			role = "admin"
		} else if u.Role == "admin" {
			n, err := q.CountAdmins(ctx)
			if err != nil {
				return err
			}
			if n <= 1 {
				return ErrLastAdmin
			}
		}
		if err := q.SetUserRole(ctx, db.SetUserRoleParams{Role: role, ID: targetID}); err != nil {
			return err
		}
		u.Role = role
		updated = u
		return nil
	})
	if err != nil {
		return nil, err
	}
	return &AdminUser{
		ID:        updated.ID,
		Email:     updated.Email,
		Name:      displayName(updated.Name),
		IsAdmin:   updated.Role == "admin",
		CreatedAt: unix(updated.CreatedAt),
	}, nil
}
