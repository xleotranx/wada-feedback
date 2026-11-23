-- name: CreateComment :one
INSERT INTO comments (post_id, author_id, body) VALUES (?, ?, ?)
RETURNING *;

-- name: GetComment :one
SELECT * FROM comments WHERE id = ?;

-- name: ListComments :many
SELECT c.*, COALESCE(u.name, '') AS author_name, u.role AS author_role
FROM comments c
JOIN users u ON u.id = c.author_id
WHERE c.post_id = ?
ORDER BY c.created_at, c.id;

-- name: DeleteComment :exec
DELETE FROM comments WHERE id = ?;
