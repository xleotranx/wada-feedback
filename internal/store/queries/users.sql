-- name: GetUserByEmail :one
SELECT * FROM users WHERE email = ?;

-- name: GetUserByID :one
SELECT * FROM users WHERE id = ?;

-- name: ListAdmins :many
SELECT id, email, name, lang, notify_status FROM users WHERE role = 'admin';

-- name: CreateUser :one
INSERT INTO users (email, role, lang) VALUES (?, ?, ?)
RETURNING *;

-- name: SetUserLang :one
UPDATE users SET lang = ? WHERE id = ?
RETURNING *;

-- name: UpdateUserName :one
UPDATE users SET name = ? WHERE id = ?
RETURNING *;

-- name: SetUserNotify :one
UPDATE users SET notify_status = ? WHERE id = ?
RETURNING *;

-- name: SetUserRole :exec
UPDATE users SET role = ? WHERE id = ?;

-- name: ListUsers :many
SELECT id, email, name, role, created_at
FROM users
ORDER BY CASE WHEN role = 'admin' THEN 0 ELSE 1 END, created_at DESC;

-- name: CountAdmins :one
SELECT COUNT(*) FROM users WHERE role = 'admin';

-- name: CreateSession :exec
INSERT INTO sessions (token_hash, user_id, expires_at, created_at) VALUES (?, ?, ?, ?);

-- name: GetSessionUser :one
SELECT u.*, s.expires_at AS session_expires_at
FROM sessions s
JOIN users u ON u.id = s.user_id
WHERE s.token_hash = @token_hash AND s.expires_at > @now
  AND s.created_at > @min_created;

-- name: ExtendSession :exec
UPDATE sessions SET expires_at = ? WHERE token_hash = ?;

-- name: DeleteSession :exec
DELETE FROM sessions WHERE token_hash = ?;

-- name: DeleteUserSessions :exec
DELETE FROM sessions WHERE user_id = ?;

-- name: DeleteExpiredSessions :exec
DELETE FROM sessions WHERE expires_at <= ?;

-- name: CreateLoginToken :exec
INSERT INTO login_tokens (token_hash, email, expires_at, lang, intent_hash) VALUES (?, ?, ?, ?, ?);

-- name: CountRecentLoginTokens :one
SELECT COUNT(*) FROM login_tokens WHERE email = @email AND created_at > @since;

-- name: UseLoginToken :one
UPDATE login_tokens SET used_at = @now
WHERE token_hash = @token_hash AND used_at IS NULL AND expires_at > @now
  AND intent_hash IS NOT NULL AND intent_hash = @intent_hash
RETURNING email, lang;

-- name: DeleteLoginTokensForEmail :exec
DELETE FROM login_tokens WHERE email = ?;

-- name: DeleteOldLoginTokens :exec
DELETE FROM login_tokens WHERE expires_at <= ?;

-- name: SetLoginCode :exec
UPDATE login_tokens SET code_hash = @code_hash WHERE token_hash = @token_hash;

-- name: GetLiveLoginCode :one
SELECT token_hash, CAST(code_hash AS TEXT) AS code_hash, code_attempts FROM login_tokens
WHERE email = @email AND intent_hash = @intent_hash AND used_at IS NULL AND expires_at > @now
  AND code_hash IS NOT NULL
ORDER BY created_at DESC, rowid DESC
LIMIT 1;

-- name: AddLoginCodeAttempt :exec
UPDATE login_tokens SET code_attempts = code_attempts + 1 WHERE token_hash = ?;

-- name: GetLoginCodeFailures :one
SELECT failures, window_start FROM login_code_failures WHERE email = ?;

-- name: SetLoginCodeFailures :exec
INSERT INTO login_code_failures (email, failures, window_start) VALUES (@email, @failures, @window_start)
ON CONFLICT (email) DO UPDATE SET failures = excluded.failures, window_start = excluded.window_start;

-- name: DeleteOldLoginCodeFailures :exec
DELETE FROM login_code_failures WHERE window_start < ?;
