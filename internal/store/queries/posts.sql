-- name: CreatePost :one
INSERT INTO posts (author_id, title, body) VALUES (?, ?, ?)
RETURNING id;

-- name: GetPost :one
SELECT
    p.*,
    COALESCE(a.name, '') AS author_name,
    COALESCE(r.name, '') AS response_by_name,
    EXISTS (SELECT 1 FROM votes v WHERE v.post_id = p.id AND v.user_id = @viewer_id) AS voted
FROM posts p
JOIN users a ON a.id = p.author_id
LEFT JOIN users r ON r.id = p.response_by
WHERE p.id = @id;

-- name: GetPostMeta :one
SELECT id, author_id, status, title FROM posts WHERE id = ?;

-- name: UpdatePost :exec
UPDATE posts SET title = ?, body = ?, updated_at = unixepoch() WHERE id = ?;

-- name: DeletePost :exec
DELETE FROM posts WHERE id = ?;

-- name: SetPostStatus :exec
UPDATE posts
SET status = ?, response = ?, response_by = ?, updated_at = unixepoch()
WHERE id = ?;

-- name: AddVoteCount :one
UPDATE posts SET vote_count = vote_count + @delta WHERE id = @id
RETURNING vote_count;

-- name: AddCommentCount :exec
UPDATE posts SET comment_count = comment_count + @delta WHERE id = @id;

-- name: CountPostsByAuthorSince :one
SELECT COUNT(*) FROM posts WHERE author_id = @author_id AND created_at > @since;

-- name: InsertVote :execrows
INSERT INTO votes (post_id, user_id) VALUES (?, ?)
ON CONFLICT DO NOTHING;

-- name: DeleteVote :execrows
DELETE FROM votes WHERE post_id = ? AND user_id = ?;

-- name: ListSubscriberEmails :many
SELECT DISTINCT u.email
FROM users u
WHERE u.id = (SELECT author_id FROM posts WHERE posts.id = @post_id)
   OR u.id IN (SELECT user_id FROM votes WHERE votes.post_id = @post_id);

-- name: GetPostAuthorEmail :one
SELECT u.email FROM posts p JOIN users u ON u.id = p.author_id WHERE p.id = ?;
