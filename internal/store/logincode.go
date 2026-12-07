package store

import (
	"context"
	"database/sql"
	"errors"
)

// ErrCodeLocked means this email has had too many wrong sign-in codes lately.
var ErrCodeLocked = errors.New("too many wrong codes")

// SetLoginCode attaches a hashed sign-in code to a login token.
func (s *Store) SetLoginCode(ctx context.Context, tokenHash, codeHash string) error {
	_, err := s.DB.ExecContext(ctx, `UPDATE login_tokens SET code_hash = ? WHERE token_hash = ?`, codeHash, tokenHash)
	return err
}

// CodeLimits bounds guessing: per code, and per email across codes in a window.
type CodeLimits struct {
	PerCode     int64
	PerEmail    int64
	EmailWindow int64 // seconds
}

// CheckLoginCode finds the newest live code for this email and browser intent
// and asks match whether the entered code fits it. A wrong guess is counted
// against the code and the email; a code that runs out of tries stops working.
// It returns the token hash to consume, or "" for no match.
func (s *Store) CheckLoginCode(ctx context.Context, email, intentHash string, now int64, lim CodeLimits, match func(tokenHash, codeHash string) bool) (string, error) {
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return "", err
	}
	defer tx.Rollback() //nolint:errcheck // no-op after commit

	var failures, windowStart int64
	err = tx.QueryRowContext(ctx, `SELECT failures, window_start FROM login_code_failures WHERE email = ?`, email).Scan(&failures, &windowStart)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return "", err
	}
	if now-windowStart >= lim.EmailWindow {
		failures, windowStart = 0, now
	}
	if failures >= lim.PerEmail {
		return "", ErrCodeLocked
	}

	var tokenHash, codeHash string
	var attempts int64
	err = tx.QueryRowContext(ctx, `
		SELECT token_hash, code_hash, code_attempts FROM login_tokens
		WHERE email = ? AND intent_hash = ? AND used_at IS NULL AND expires_at > ? AND code_hash IS NOT NULL
		ORDER BY created_at DESC, rowid DESC LIMIT 1`, email, intentHash, now).Scan(&tokenHash, &codeHash, &attempts)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	if attempts < lim.PerCode && match(tokenHash, codeHash) {
		return tokenHash, tx.Commit()
	}
	if _, err := tx.ExecContext(ctx, `UPDATE login_tokens SET code_attempts = code_attempts + 1 WHERE token_hash = ?`, tokenHash); err != nil {
		return "", err
	}
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO login_code_failures (email, failures, window_start) VALUES (?, ?, ?)
		ON CONFLICT (email) DO UPDATE SET failures = excluded.failures, window_start = excluded.window_start`,
		email, failures+1, windowStart); err != nil {
		return "", err
	}
	return "", tx.Commit()
}

// DeleteOldCodeFailures drops failure windows that ended before cutoff.
func (s *Store) DeleteOldCodeFailures(ctx context.Context, cutoff int64) error {
	_, err := s.DB.ExecContext(ctx, `DELETE FROM login_code_failures WHERE window_start < ?`, cutoff)
	return err
}
