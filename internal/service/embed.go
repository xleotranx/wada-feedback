package service

import (
	"context"
	"time"

	"wada-feedback/internal/store/db"
)

// EmbedSessionTTL is short: the widget can ask for a new token at any time.
const EmbedSessionTTL = 12 * time.Hour

// CreateEmbedSession starts a session for the widget and returns its raw token.
// A cross-site iframe never receives the SameSite=Lax cookie, so it sends this
// token as a bearer credential instead. It is a normal session row: logout-all
// revokes it and expired-session cleanup removes it.
func (s *Service) CreateEmbedSession(ctx context.Context, u *User) (string, time.Time, error) {
	if u == nil {
		return "", time.Time{}, ErrUnauthorized
	}
	now := s.Now()
	token := newToken()
	expires := now.Add(EmbedSessionTTL)
	err := s.store.CreateSession(ctx, db.CreateSessionParams{
		TokenHash: s.hashToken(token), UserID: u.ID,
		ExpiresAt: expires.Unix(), CreatedAt: now.Unix(),
	})
	if err != nil {
		return "", time.Time{}, err
	}
	return token, expires, nil
}
