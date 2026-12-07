package store

import (
	"context"
	"database/sql"
	"errors"
)

// APIToken is one admin-created API token (never the raw secret).
type APIToken struct {
	ID         int64
	Name       string
	Prefix     string
	Scope      string
	UserID     int64
	UserEmail  string
	CreatedAt  int64
	LastUsedAt sql.NullInt64
}

func (s *Store) CreateAPIToken(ctx context.Context, name, hash, prefix, scope string, userID int64) (APIToken, error) {
	t := APIToken{Name: name, Prefix: prefix, Scope: scope, UserID: userID}
	err := s.DB.QueryRowContext(ctx,
		`INSERT INTO api_tokens (name, token_hash, prefix, scope, user_id) VALUES (?, ?, ?, ?, ?)
		 RETURNING id, created_at`, name, hash, prefix, scope, userID).Scan(&t.ID, &t.CreatedAt)
	return t, err
}

func (s *Store) CountActiveAPITokens(ctx context.Context) (int64, error) {
	var n int64
	err := s.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM api_tokens WHERE revoked_at IS NULL`).Scan(&n)
	return n, err
}

// ListAPITokens returns live tokens, newest first.
func (s *Store) ListAPITokens(ctx context.Context) ([]APIToken, error) {
	rows, err := s.DB.QueryContext(ctx, `
		SELECT t.id, t.name, t.prefix, t.scope, t.user_id, u.email, t.created_at, t.last_used_at
		FROM api_tokens t JOIN users u ON u.id = t.user_id
		WHERE t.revoked_at IS NULL ORDER BY t.id DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []APIToken
	for rows.Next() {
		var t APIToken
		if err := rows.Scan(&t.ID, &t.Name, &t.Prefix, &t.Scope, &t.UserID, &t.UserEmail, &t.CreatedAt, &t.LastUsedAt); err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

// RevokeAPIToken reports whether a live token was revoked.
func (s *Store) RevokeAPIToken(ctx context.Context, id, now int64) (bool, error) {
	res, err := s.DB.ExecContext(ctx, `UPDATE api_tokens SET revoked_at = ? WHERE id = ? AND revoked_at IS NULL`, now, id)
	if err != nil {
		return false, err
	}
	n, _ := res.RowsAffected()
	return n > 0, nil
}

// UseAPIToken looks up a live token by hash and records the use at most once a minute.
func (s *Store) UseAPIToken(ctx context.Context, hash string, now int64) (userID int64, scope string, err error) {
	var id int64
	err = s.DB.QueryRowContext(ctx,
		`SELECT id, user_id, scope FROM api_tokens WHERE token_hash = ? AND revoked_at IS NULL`, hash).Scan(&id, &userID, &scope)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, "", nil
	}
	if err != nil {
		return 0, "", err
	}
	_, err = s.DB.ExecContext(ctx,
		`UPDATE api_tokens SET last_used_at = ? WHERE id = ? AND (last_used_at IS NULL OR last_used_at < ?)`, now, id, now-60)
	return userID, scope, err
}
