package service

import (
	"context"
	"database/sql"
	"strings"
	"time"

	"wada-feedback/internal/store/db"
)

const (
	apiTokenPrefix = "wfk_"
	maxAPITokens   = 20
)

// APIToken is an admin-created token as listed in settings. The secret is only
// in CreatedAPIToken.Token, once.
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

// IsAPIToken tells a personal API token apart from an embed session token.
func IsAPIToken(raw string) bool { return strings.HasPrefix(raw, apiTokenPrefix) }

// requireSessionAdmin keeps token management to signed-in admins, so a leaked
// token cannot mint more tokens or hide itself.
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
	n, err := s.store.CountActiveAPITokens(ctx)
	if err != nil {
		return nil, err
	}
	if n >= maxAPITokens {
		return nil, invalid("too_many_tokens", "You can have up to 20 tokens. Revoke one you no longer use.")
	}
	raw := apiTokenPrefix + newToken()
	prefix := raw[:len(apiTokenPrefix)+6]
	row, err := s.store.CreateAPIToken(ctx, db.CreateAPITokenParams{
		Name: name, TokenHash: s.hashToken(raw), Prefix: prefix, Scope: scope, UserID: admin.ID,
	})
	if err != nil {
		return nil, err
	}
	return &CreatedAPIToken{
		APIToken: APIToken{ID: row.ID, Name: name, Prefix: prefix, Scope: scope, CreatedBy: admin.Email, CreatedAt: unix(row.CreatedAt)},
		Token:    raw,
	}, nil
}

func (s *Service) ListAPITokens(ctx context.Context, admin *User) ([]APIToken, error) {
	if err := requireSessionAdmin(admin); err != nil {
		return nil, err
	}
	rows, err := s.store.ListAPITokens(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]APIToken, 0, len(rows))
	for _, r := range rows {
		t := APIToken{ID: r.ID, Name: r.Name, Prefix: r.Prefix, Scope: r.Scope, CreatedBy: r.UserEmail, CreatedAt: unix(r.CreatedAt)}
		if r.LastUsedAt.Valid {
			at := unix(r.LastUsedAt.Int64)
			t.LastUsedAt = &at
		}
		out = append(out, t)
	}
	return out, nil
}

func (s *Service) RevokeAPIToken(ctx context.Context, admin *User, id int64) error {
	if err := requireSessionAdmin(admin); err != nil {
		return err
	}
	n, err := s.store.RevokeAPIToken(ctx, db.RevokeAPITokenParams{ID: id, Now: sql.NullInt64{Int64: s.Now().Unix(), Valid: true}})
	if err != nil {
		return err
	}
	if n == 0 {
		return newErr(KindNotFound, "not_found", "Not found.")
	}
	return nil
}

// APITokenUser resolves a bearer API token to the user who created it, with
// that user's current role. A read token may only make safe (GET/HEAD) requests.
func (s *Service) APITokenUser(ctx context.Context, raw, method string) (*User, error) {
	tok, err := s.store.GetLiveAPIToken(ctx, s.hashToken(raw))
	if isNoRows(err) {
		return nil, ErrInvalidAPIToken
	}
	if err != nil {
		return nil, err
	}
	// Recorded at most once a minute, so busy scripts don't write on every call.
	if err := s.store.TouchAPIToken(ctx, db.TouchAPITokenParams{ID: tok.ID, Now: sql.NullInt64{Int64: s.Now().Unix(), Valid: true}}); err != nil {
		return nil, err
	}
	scope := tok.Scope
	row, err := s.store.GetUserByID(ctx, tok.UserID)
	if isNoRows(err) {
		return nil, ErrInvalidAPIToken
	}
	if err != nil {
		return nil, err
	}
	if scope == "read" && method != "GET" && method != "HEAD" && method != "OPTIONS" {
		return nil, ErrTokenReadOnly
	}
	u := toUser(row)
	u.TokenScope = scope
	return u, nil
}
