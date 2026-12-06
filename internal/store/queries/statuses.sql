-- name: ListStatuses :many
SELECT s.slug, s.name, s.kind, s.position, COUNT(p.id) AS post_count
FROM statuses s
LEFT JOIN posts p ON p.status_key = s.slug AND p.merged_into_id IS NULL
GROUP BY s.slug
ORDER BY CASE s.kind
    WHEN 'open' THEN 0
    WHEN 'planned' THEN 1
    WHEN 'in_progress' THEN 2
    WHEN 'done' THEN 3
    ELSE 4
END, s.position, s.slug;

-- name: GetStatus :one
SELECT * FROM statuses WHERE slug = ?;

-- name: GetDefaultStatus :one
SELECT * FROM statuses WHERE kind = 'open' ORDER BY position, slug LIMIT 1;

-- name: CountStatusesByKind :one
SELECT COUNT(*) FROM statuses WHERE kind = ?;

-- name: NextStatusPosition :one
SELECT COALESCE(MAX(position), -1) + 1 FROM statuses WHERE kind = ?;

-- name: CreateStatus :one
INSERT INTO statuses (slug, name, kind, position) VALUES (?, ?, ?, ?)
RETURNING *;

-- name: RenameStatus :one
UPDATE statuses SET name = ? WHERE slug = ? RETURNING *;

-- name: CountStatusPosts :one
SELECT COUNT(*) FROM posts WHERE status_key = ? AND merged_into_id IS NULL;

-- name: MoveStatusPosts :exec
UPDATE posts SET status = ?, status_key = ? WHERE status_key = ?;

-- name: MoveStatusNotifications :exec
UPDATE notifications SET status = ? WHERE status = ?;

-- name: DeleteStatus :exec
DELETE FROM statuses WHERE slug = ?;
