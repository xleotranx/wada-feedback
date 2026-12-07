-- name: CreateComment :one
INSERT INTO comments (post_id, author_id, body) VALUES (?, ?, ?)
RETURNING *;

-- name: GetComment :one
SELECT * FROM comments WHERE id = ?;

-- name: ListComments :many
SELECT c.*, COALESCE(u.name, '') AS author_name, u.role AS author_role
FROM comments c
JOIN users u ON u.id = c.author_id
WHERE c.post_id = @post_id
  AND (CAST(@before AS INTEGER) = 0 OR c.id < @before)
ORDER BY c.id DESC
LIMIT @lim;

-- name: DeleteComment :exec
DELETE FROM comments WHERE id = ?;

-- name: ListCommentSubscribers :many
SELECT DISTINCT u.id, u.email, u.lang
FROM users u
WHERE u.notify_status = 1
  AND (u.id = (SELECT author_id FROM posts WHERE posts.id = @post_id)
       OR u.id IN (SELECT author_id FROM comments WHERE comments.post_id = @post_id));

-- name: ImportComment :one
INSERT INTO comments (post_id, author_id, body, created_at) VALUES (?, ?, ?, ?)
RETURNING id;

-- name: EditComment :exec
UPDATE comments SET body = @body, edited_at = @edited_at WHERE id = @id;
