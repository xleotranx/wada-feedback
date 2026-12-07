package store

import (
	"context"
	"database/sql"
	"errors"

	"wada-feedback/internal/store/db"
)

// ErrCodeLocked means this email has had too many wrong sign-in codes lately.
var ErrCodeLocked = errors.New("too many wrong codes")

// CodeLimits bounds guessing: per code, and per email across codes in a window.
type CodeLimits struct {
	PerCode     int64
	PerEmail    int64
	EmailWindow int64 // seconds
}

// CheckLoginCode finds the newest live code for this email and browser intent
// and asks match whether the entered code fits it, in one transaction. A wrong
// guess is counted against the code and the email; a code that runs out of
// tries stops working. It returns the token hash to consume, or "" for no match.
func (s *Store) CheckLoginCode(ctx context.Context, email, intentHash string, now int64, lim CodeLimits, match func(tokenHash, codeHash string) bool) (tokenHash string, err error) {
	err = s.Tx(ctx, func(q *db.Queries) error {
		f, err := q.GetLoginCodeFailures(ctx, email)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return err
		}
		if now-f.WindowStart >= lim.EmailWindow {
			f = db.GetLoginCodeFailuresRow{WindowStart: now}
		}
		if f.Failures >= lim.PerEmail {
			return ErrCodeLocked
		}
		live, err := q.GetLiveLoginCode(ctx, db.GetLiveLoginCodeParams{
			Email: email, IntentHash: sql.NullString{String: intentHash, Valid: true}, Now: now,
		})
		if errors.Is(err, sql.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		if live.CodeAttempts < lim.PerCode && match(live.TokenHash, live.CodeHash) {
			tokenHash = live.TokenHash
			return nil
		}
		if err := q.AddLoginCodeAttempt(ctx, live.TokenHash); err != nil {
			return err
		}
		return q.SetLoginCodeFailures(ctx, db.SetLoginCodeFailuresParams{
			Email: email, Failures: f.Failures + 1, WindowStart: f.WindowStart,
		})
	})
	return tokenHash, err
}
