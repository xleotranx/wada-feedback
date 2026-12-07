package service

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"math/big"
	"net/mail"
	"net/url"
	"strconv"
	"strings"
	"time"

	mailer "wada-feedback/internal/mail"
	"wada-feedback/internal/store"
)

const (
	LoginTokenTTL     = 15 * time.Minute
	SessionTTL        = 30 * 24 * time.Hour
	SessionMaxAge     = 90 * 24 * time.Hour
	EmbedSessionTTL   = 12 * time.Hour
	sessionRefreshAge = 24 * time.Hour
	maxLinksPerEmail  = 3
	loginCodeTries    = 5
	loginCodeDayTries = 20
	maxNameLen        = 50
	apiTokenPrefix    = "wfk_"
	maxAPITokens      = 20
)

func newToken() string {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		panic(err)
	}
	return base64.RawURLEncoding.EncodeToString(b)
}

func newLoginCode() string {
	n, err := rand.Int(rand.Reader, big.NewInt(1_000_000))
	if err != nil {
		panic(err)
	}
	return fmt.Sprintf("%06d", n.Int64())
}

func (s *Service) codeHash(tokenHash, code string) string { return s.hashToken("signin-code:" + tokenHash + ":" + code) }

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

func SafeRedirect(p string) string {
	if !strings.HasPrefix(p, "/") || strings.HasPrefix(p, "//") || strings.HasPrefix(p, "/\\") ||
		p == "/api" || strings.HasPrefix(p, "/api/") || strings.Contains(p, "\\") ||
		strings.IndexFunc(p, func(r rune) bool { return r < 0x20 || r == 0x7f }) >= 0 {
		return "/"
	}
	return p
}

func (s *Service) isBootstrapAdmin(email string) bool {
	for _, part := range strings.Split(s.opts.AdminEmail, ",") {
		if e := strings.TrimSpace(part); e != "" && strings.EqualFold(email, e) {
			return true
		}
	}
	return false
}

func (s *Service) emailDomainAllowed(ctx context.Context, email string) bool {
	domains := s.allowedDomains(ctx)
	if len(domains) == 0 || s.isBootstrapAdmin(email) {
		return true
	}
	if u, err := s.store.GetUserByEmail(ctx, email); err == nil && u.Role == "admin" {
		return true
	}
	_, dom, _ := strings.Cut(email, "@")
	for _, d := range domains {
		if strings.EqualFold(dom, d) {
			return true
		}
	}
	return false
}

func (s *Service) RequestLink(ctx context.Context, rawEmail, redirect, locale string) (string, error) {
	email, err := normalizeEmail(rawEmail)
	if err != nil {
		return "", err
	}
	if !s.emailDomainAllowed(ctx, email) {
		return "", nil
	}
	l, now := parseLang(locale), s.Now()
	intent, token, code := newToken(), newToken(), newLoginCode()
	tokenHash := s.hashToken(token)
	if err := s.store.Tx(ctx, func(q *store.Queries) error {
		n, err := q.CountRecentLoginTokens(ctx, email, now.Add(-LoginTokenTTL).Unix())
		if err != nil {
			return err
		}
		if n >= maxLinksPerEmail {
			if err := q.DeleteLoginTokensForEmail(ctx, email); err != nil {
				return err
			}
		}
		return q.CreateLoginToken(ctx, tokenHash, email, now.Add(LoginTokenTTL).Unix(), string(l), s.hashToken(intent), s.codeHash(tokenHash, code))
	}); err != nil {
		return "", err
	}
	q := url.Values{"token": {token}}
	if r := SafeRedirect(redirect); r != "/" {
		q.Set("redirect", r)
	}
	subject, body := signInEmail(l, s.SiteNameCtx(ctx), s.opts.BaseURL+"/signin/check#"+q.Encode(), code)
	if err := s.mail.Send(ctx, mailer.Message{To: email, Subject: subject, Body: body}); err != nil {
		return "", err
	}
	return intent, nil
}

func (s *Service) VerifyLink(ctx context.Context, token, intent string) (string, *User, bool, error) {
	if token == "" || intent == "" {
		return "", nil, false, ErrInvalidLink
	}
	return s.signInWithToken(ctx, s.hashToken(token), intent)
}

func (s *Service) VerifyCode(ctx context.Context, rawEmail, code, intent string) (string, *User, bool, error) {
	email, err := normalizeEmail(rawEmail)
	code = strings.Join(strings.Fields(code), "")
	if err != nil || intent == "" || len(code) != 6 || strings.Trim(code, "0123456789") != "" {
		return "", nil, false, ErrInvalidCode
	}
	tokenHash, err := s.store.CheckLoginCode(ctx, email, s.hashToken(intent), s.Now().Unix(), store.CodeLimits{
		PerCode: loginCodeTries, PerEmail: loginCodeDayTries, EmailWindow: 86400,
	}, func(tokenHash, stored string) bool {
		return hmac.Equal([]byte(stored), []byte(s.codeHash(tokenHash, code)))
	})
	if errors.Is(err, store.ErrCodeLocked) {
		return "", nil, false, ErrCodeLocked
	}
	if err != nil {
		return "", nil, false, err
	}
	if tokenHash == "" {
		return "", nil, false, ErrInvalidCode
	}
	return s.signInWithToken(ctx, tokenHash, intent)
}

func (s *Service) signInWithToken(ctx context.Context, tokenHash, intent string) (sessionToken string, user *User, isNew bool, err error) {
	now := s.Now()
	err = s.store.Tx(ctx, func(q *store.Queries) error {
		email, tokLang, err := q.UseLoginToken(ctx, tokenHash, now.Unix(), s.hashToken(intent))
		if isNoRows(err) {
			return ErrInvalidLink
		} else if err != nil {
			return err
		}
		isAdminEmail := s.isBootstrapAdmin(email)
		u, err := q.GetUserByEmail(ctx, email)
		switch {
		case isNoRows(err):
			role := "member"
			if isAdminEmail {
				if ok, err := s.hasAdminSeat(ctx, q); err != nil {
					return err
				} else if ok {
					role = "admin"
				} else {
					s.log.Warn("bootstrap admin skipped: admin seats are full", "email", email)
				}
			}
			if u, err = q.CreateUser(ctx, email, role, string(parseLang(tokLang))); err != nil {
				return err
			}
			isNew = true
		case err != nil:
			return err
		case isAdminEmail && u.Role != "admin":
			if ok, err := s.hasAdminSeat(ctx, q); err != nil {
				return err
			} else if !ok {
				s.log.Warn("bootstrap admin skipped: admin seats are full", "email", email)
				break
			}
			if err := q.SetUserRole(ctx, "admin", u.ID); err != nil {
				return err
			}
			u.Role = "admin"
		}
		sessionToken = newToken()
		user = toUser(u)
		return q.CreateSession(ctx, s.hashToken(sessionToken), u.ID, now.Add(SessionTTL).Unix(), now.Unix())
	})
	if err != nil {
		return "", nil, false, err
	}
	return sessionToken, user, isNew, nil
}

func (s *Service) SessionUser(ctx context.Context, token string) (*User, bool, error) {
	return s.sessionUser(ctx, token, true)
}

func (s *Service) EmbedSessionUser(ctx context.Context, token string) (*User, error) {
	u, _, err := s.sessionUser(ctx, token, false)
	return u, err
}

func (s *Service) sessionUser(ctx context.Context, token string, refresh bool) (*User, bool, error) {
	if token == "" {
		return nil, false, nil
	}
	now, hash := s.Now(), s.hashToken(token)
	row, expiresAt, err := s.store.GetSessionUser(ctx, hash, now.Unix(), now.Add(-SessionMaxAge).Unix())
	if isNoRows(err) {
		return nil, false, nil
	} else if err != nil {
		return nil, false, err
	}
	refreshed := false
	if refresh && time.Unix(expiresAt, 0).Sub(now) < SessionTTL-sessionRefreshAge {
		if err := s.store.ExtendSession(ctx, now.Add(SessionTTL).Unix(), hash); err != nil {
			return nil, false, err
		}
		refreshed = true
	}
	return toUser(row), refreshed, nil
}

func (s *Service) CreateEmbedSession(ctx context.Context, u *User) (string, time.Time, error) {
	if err := requireUser(u); err != nil {
		return "", time.Time{}, err
	}
	now, token := s.Now(), newToken()
	expires := now.Add(EmbedSessionTTL)
	if err := s.store.CreateSession(ctx, s.hashToken(token), u.ID, expires.Unix(), now.Unix()); err != nil {
		return "", time.Time{}, err
	}
	return token, expires, nil
}

func (s *Service) Logout(ctx context.Context, token string) error {
	if token == "" {
		return nil
	}
	return s.store.DeleteSession(ctx, s.hashToken(token))
}

func (s *Service) LogoutAll(ctx context.Context, u *User) error {
	if err := requireUser(u); err != nil {
		return err
	}
	return s.store.DeleteUserSessions(ctx, u.ID)
}

func (s *Service) SetNotify(ctx context.Context, u *User, notify bool) (*User, error) {
	if err := requireUser(u); err != nil {
		return nil, err
	}
	var on int64
	if notify {
		on = 1
	}
	row, err := s.store.SetUserNotify(ctx, on, u.ID)
	if err != nil {
		return nil, err
	}
	return toUser(row), nil
}

func (s *Service) SetLang(ctx context.Context, u *User, locale string) (*User, error) {
	if err := requireUser(u); err != nil {
		return nil, err
	}
	if !validLang(locale) {
		return nil, invalid("invalid_lang", "Unknown language.")
	}
	row, err := s.store.SetUserLang(ctx, locale, u.ID)
	if err != nil {
		return nil, err
	}
	return toUser(row), nil
}

func (s *Service) UnsubscribeToken(id int64) string { return s.hashToken("unsubscribe:" + strconv.FormatInt(id, 10)) }

func (s *Service) UnsubscribeURL(id int64) string {
	return s.opts.BaseURL + "/unsubscribed#" + url.Values{"u": {strconv.FormatInt(id, 10)}, "token": {s.UnsubscribeToken(id)}}.Encode()
}

func (s *Service) Unsubscribe(ctx context.Context, id int64, token string) error {
	if id <= 0 || !hmac.Equal([]byte(token), []byte(s.UnsubscribeToken(id))) {
		return ErrInvalidUnsub
	}
	_, err := s.store.SetUserNotify(ctx, 0, id)
	if isNoRows(err) {
		return ErrInvalidUnsub
	}
	return err
}

func (s *Service) UpdateName(ctx context.Context, u *User, name string) (*User, error) {
	if err := requireUser(u); err != nil {
		return nil, err
	}
	name = cleanLine(name)
	if runeLen(name) > maxNameLen {
		return nil, invalid("invalid_name", fmt.Sprintf("Please keep your name under %d characters.", maxNameLen))
	}
	row, err := s.store.UpdateUserName(ctx, name, u.ID)
	if err != nil {
		return nil, err
	}
	return toUser(row), nil
}

func (s *Service) Cleanup(ctx context.Context) error {
	now := s.Now().Unix()
	for _, fn := range []func() error{
		func() error { return s.store.DeleteExpiredSessions(ctx, now) },
		func() error { return s.store.DeleteOldLoginTokens(ctx, now-86400) },
		func() error { return s.store.DeleteOldLoginCodeFailures(ctx, now-86400) },
		func() error { return s.cleanupOrphanAttachments(ctx) },
		func() error { return s.cleanupOrphanFiles(ctx) },
	} {
		if err := fn(); err != nil {
			return err
		}
	}
	return nil
}

func toUser(u store.User) *User {
	return &User{ID: u.ID, Email: u.Email, Name: u.Name, IsAdmin: u.Role == "admin", Notify: u.NotifyStatus != 0, Lang: u.Lang}
}

type AdminUser struct {
	ID        int64     `json:"id"`
	Email     string    `json:"email"`
	Name      string    `json:"name"`
	IsAdmin   bool      `json:"isAdmin"`
	CreatedAt time.Time `json:"createdAt"`
}

func toAdminUser(r store.User) AdminUser {
	return AdminUser{ID: r.ID, Email: r.Email, Name: r.Name, IsAdmin: r.Role == "admin", CreatedAt: unix(r.CreatedAt)}
}

func (s *Service) ListUsers(ctx context.Context, admin *User) ([]AdminUser, error) {
	if err := requireAdmin(admin); err != nil {
		return nil, err
	}
	rows, err := s.store.ListUsers(ctx)
	if err != nil {
		return nil, err
	}
	return mapSlice(rows, toAdminUser), nil
}

func (s *Service) hasAdminSeat(ctx context.Context, q *store.Queries) (bool, error) {
	if s.adminLimit == 0 {
		return true, nil
	}
	n, err := q.CountAdmins(ctx)
	return n < int64(s.adminLimit), err
}

func (s *Service) SetUserRole(ctx context.Context, admin *User, targetID int64, isAdmin bool) (*AdminUser, error) {
	var updated store.User
	if err := s.adminTx(ctx, admin, func(q *store.Queries) error {
		u, err := q.GetUserByID(ctx, targetID)
		if err != nil {
			return orNotFound(err, ErrUserNotFound)
		}
		if isAdmin && u.Role != "admin" {
			if ok, err := s.hasAdminSeat(ctx, q); err != nil {
				return err
			} else if !ok {
				return ErrAdminLimit
			}
		}
		role := "member"
		if isAdmin {
			role = "admin"
		} else if u.Role == "admin" {
			if s.isBootstrapAdmin(u.Email) {
				return ErrBootstrapAdmin
			}
			if n, err := q.CountAdmins(ctx); err != nil {
				return err
			} else if n <= 1 {
				return ErrLastAdmin
			}
		}
		if err := q.SetUserRole(ctx, role, targetID); err != nil {
			return err
		}
		u.Role = role
		updated = u
		return nil
	}); err != nil {
		return nil, err
	}
	res := toAdminUser(updated)
	return &res, nil
}

type APIToken struct {
	ID         int64      `json:"id"`
	Name       string     `json:"name"`
	Prefix     string     `json:"prefix"`
	Scope      string     `json:"scope"`
	CreatedBy  string     `json:"createdBy"`
	CreatedAt  time.Time  `json:"createdAt"`
	LastUsedAt *time.Time `json:"lastUsedAt,omitempty"`
}

type CreatedAPIToken struct {
	APIToken
	Token string `json:"token"`
}

func IsAPIToken(raw string) bool { return strings.HasPrefix(raw, apiTokenPrefix) }

func requireSessionAdmin(u *User) error {
	if !u.Admin() || u.TokenScope != "" {
		return ErrForbidden
	}
	return nil
}

func (s *Service) CreateAPIToken(ctx context.Context, admin *User, name, scope string) (*CreatedAPIToken, error) {
	if err := requireSessionAdmin(admin); err != nil {
		return nil, err
	}
	name = cleanLine(name)
	if n := runeLen(name); n < 1 || n > 60 {
		return nil, invalid("invalid_token_name", "Give the token a name between 1 and 60 characters.")
	}
	if scope != "read" && scope != "write" {
		return nil, invalid("invalid_token_scope", "Choose read-only or read and write.")
	}
	raw := apiTokenPrefix + newToken()
	prefix := raw[:len(apiTokenPrefix)+6]
	var id, createdAt int64
	if err := s.store.Tx(ctx, func(q *store.Queries) error {
		n, err := q.CountActiveAPITokens(ctx)
		if err != nil {
			return err
		}
		if n >= maxAPITokens {
			return invalid("too_many_tokens", "You can have up to 20 tokens. Revoke one you no longer use.")
		}
		id, createdAt, err = q.CreateAPIToken(ctx, name, s.hashToken(raw), prefix, scope, admin.ID)
		return err
	}); err != nil {
		return nil, err
	}
	return &CreatedAPIToken{APIToken: APIToken{ID: id, Name: name, Prefix: prefix, Scope: scope, CreatedBy: admin.Email, CreatedAt: unix(createdAt)}, Token: raw}, nil
}

func (s *Service) ListAPITokens(ctx context.Context, admin *User) ([]APIToken, error) {
	if err := requireSessionAdmin(admin); err != nil {
		return nil, err
	}
	rows, err := s.store.ListAPITokens(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]APIToken, len(rows))
	for i, r := range rows {
		t := APIToken{ID: r.ID, Name: r.Name, Prefix: r.Prefix, Scope: r.Scope, CreatedBy: r.UserEmail, CreatedAt: unix(r.CreatedAt)}
		if r.LastUsedAt.Valid {
			at := unix(r.LastUsedAt.Int64)
			t.LastUsedAt = &at
		}
		out[i] = t
	}
	return out, nil
}

func (s *Service) RevokeAPIToken(ctx context.Context, admin *User, id int64) error {
	if err := requireSessionAdmin(admin); err != nil {
		return err
	}
	n, err := s.store.RevokeAPIToken(ctx, id, s.Now().Unix())
	if err != nil {
		return err
	}
	if n == 0 {
		return newErr(KindNotFound, "not_found", "Not found.")
	}
	return nil
}

func (s *Service) APITokenUser(ctx context.Context, raw, method string) (*User, error) {
	tokID, scope, row, err := s.store.GetLiveAPITokenUser(ctx, s.hashToken(raw))
	if isNoRows(err) {
		return nil, ErrInvalidAPIToken
	} else if err != nil {
		return nil, err
	}
	if scope == "read" && method != "GET" && method != "HEAD" && method != "OPTIONS" {
		return nil, ErrTokenReadOnly
	}
	if err := s.store.TouchAPIToken(ctx, tokID, s.Now().Unix()); err != nil {
		return nil, err
	}
	u := toUser(row)
	u.TokenScope = scope
	return u, nil
}
