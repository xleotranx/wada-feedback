-- name: CreateAPIToken :one
INSERT INTO api_tokens (name, token_hash, prefix, scope, user_id) VALUES (?, ?, ?, ?, ?)
RETURNING id, created_at;

-- name: CountActiveAPITokens :one
SELECT COUNT(*) FROM api_tokens WHERE revoked_at IS NULL;

-- name: ListAPITokens :many
SELECT t.id, t.name, t.prefix, t.scope, t.user_id, u.email AS user_email, t.created_at, t.last_used_at
FROM api_tokens t
JOIN users u ON u.id = t.user_id
WHERE t.revoked_at IS NULL
ORDER BY t.id DESC;

-- name: RevokeAPIToken :execrows
UPDATE api_tokens SET revoked_at = @now WHERE id = @id AND revoked_at IS NULL;

-- name: GetLiveAPIToken :one
SELECT id, user_id, scope FROM api_tokens WHERE token_hash = ? AND revoked_at IS NULL;

-- name: TouchAPIToken :exec
UPDATE api_tokens SET last_used_at = @now
WHERE id = @id AND (last_used_at IS NULL OR last_used_at < @now - 60);
