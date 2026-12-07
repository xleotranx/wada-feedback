package store

import (
	"context"
	"database/sql"
	"errors"
)

var ErrCodeLocked = errors.New("too many wrong codes")

type CodeLimits struct {
	PerCode     int64
	PerEmail    int64
	EmailWindow int64
}

func (s *Store) CheckLoginCode(ctx context.Context, email, intentHash string, now int64, lim CodeLimits, match func(tokenHash, codeHash string) bool) (tokenHash string, err error) {
	err = s.Tx(ctx, func(q *Queries) error {
		var failures, windowStart int64
		err := q.q.QueryRowContext(ctx, `SELECT failures, window_start FROM login_code_failures WHERE email = ?`, email).Scan(&failures, &windowStart)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return err
		}
		if now-windowStart >= lim.EmailWindow {
			failures, windowStart = 0, now
		}
		if failures >= lim.PerEmail {
			return ErrCodeLocked
		}
		var liveHash, codeHash string
		var attempts int64
		err = q.q.QueryRowContext(ctx,
			`SELECT token_hash, code_hash, code_attempts FROM login_tokens
			 WHERE email = ? AND intent_hash = ? AND used_at IS NULL AND expires_at > ? AND code_hash IS NOT NULL
			 ORDER BY created_at DESC, rowid DESC LIMIT 1`,
			email, intentHash, now).Scan(&liveHash, &codeHash, &attempts)
		if errors.Is(err, sql.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		if attempts < lim.PerCode && match(liveHash, codeHash) {
			tokenHash = liveHash
			return nil
		}
		if _, err := q.q.ExecContext(ctx, `UPDATE login_tokens SET code_attempts = code_attempts + 1 WHERE token_hash = ?`, liveHash); err != nil {
			return err
		}
		_, err = q.q.ExecContext(ctx,
			`INSERT INTO login_code_failures (email, failures, window_start) VALUES (?, ?, ?)
			 ON CONFLICT (email) DO UPDATE SET failures = excluded.failures, window_start = excluded.window_start`,
			email, failures+1, windowStart)
		return err
	})
	return tokenHash, err
}
