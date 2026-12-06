-- name: CreatePost :one
INSERT INTO posts (author_id, category_id, title, body, status, status_key)
VALUES (?, ?, ?, ?, ?, ?)
RETURNING id;

-- name: GetPost :one
SELECT
    p.*,
    COALESCE(a.name, '') AS author_name,
    COALESCE(r.name, '') AS response_by_name,
    COALESCE(c.slug, '') AS category_slug,
    COALESCE(c.name, '') AS category_name,
    COALESCE(mt.title, '') AS merged_into_title,
    COALESCE(st.name, '') AS status_name,
    EXISTS (SELECT 1 FROM votes v WHERE v.post_id = p.id AND v.user_id = @viewer_id) AS voted,
    EXISTS (SELECT 1 FROM post_follows f WHERE f.post_id = p.id AND f.user_id = @viewer_id) AS is_following
FROM posts p
JOIN users a ON a.id = p.author_id
LEFT JOIN users r ON r.id = p.response_by
LEFT JOIN categories c ON c.id = p.category_id
LEFT JOIN posts mt ON mt.id = p.merged_into_id
LEFT JOIN statuses st ON st.slug = p.status_key
WHERE p.id = @id;

-- name: GetPostMeta :one
SELECT id, author_id, status, status_key, title, response, response_by, vote_count, category_id, merged_into_id, changelog_published_at, updated_at FROM posts WHERE id = ?;

-- name: UpdatePost :exec
UPDATE posts SET title = ?, body = ?, category_id = ?, updated_at = unixepoch() WHERE id = ?;

-- name: DeletePost :exec
DELETE FROM posts WHERE id = ?;

-- name: SetPostStatus :exec
UPDATE posts
SET status = ?, status_key = ?, response = ?, response_by = ?, updated_at = unixepoch()
WHERE id = ?;

-- name: SetPostCategory :exec
UPDATE posts SET category_id = ?, updated_at = unixepoch() WHERE id = ?;

-- name: ListChangelog :many
SELECT
    p.*,
    COALESCE(a.name, '') AS author_name,
    COALESCE(c.slug, '') AS category_slug,
    COALESCE(c.name, '') AS category_name,
    COALESCE(st.name, '') AS status_name
FROM posts p INDEXED BY posts_changelog
JOIN users a ON a.id = p.author_id
LEFT JOIN categories c ON c.id = p.category_id
LEFT JOIN statuses st ON st.slug = p.status_key
WHERE p.changelog_published_at IS NOT NULL
  AND p.status = 'done'
  AND p.merged_into_id IS NULL
ORDER BY p.changelog_published_at DESC, p.id DESC
LIMIT ?;

-- name: PublishPostChangelog :exec
UPDATE posts SET changelog_published_at = COALESCE(changelog_published_at, ?) WHERE id = ?;

-- name: UnpublishPostChangelog :exec
UPDATE posts SET changelog_published_at = NULL WHERE id = ?;

-- name: MergeVotes :exec
INSERT OR IGNORE INTO votes (post_id, user_id, created_at)
SELECT @target_id, v.user_id, v.created_at
FROM votes v
WHERE v.post_id = @source_id;

-- name: FlattenMergedInto :exec
UPDATE posts SET merged_into_id = @target_id WHERE merged_into_id = @source_id;

-- name: ListMergedSourceIDs :many
SELECT id FROM posts WHERE merged_into_id = ? ORDER BY id;

-- name: CountVoteOverlap :one
SELECT COUNT(*)
FROM votes s
JOIN votes t ON t.user_id = s.user_id
WHERE s.post_id = @source_id AND t.post_id = @target_id;

-- name: SetPostMergedInto :exec
UPDATE posts SET merged_into_id = ?, updated_at = unixepoch() WHERE id = ?;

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

-- name: ListSubscribers :many
SELECT DISTINCT u.id, u.email, u.lang
FROM users u
WHERE u.notify_status = 1
  AND (u.id = (SELECT author_id FROM posts WHERE posts.id = @post_id)
       OR u.id IN (SELECT user_id FROM votes WHERE votes.post_id = @post_id));

-- name: ImportPost :one
INSERT INTO posts (
    author_id, category_id, title, body, status, status_key,
    response, response_by, vote_count, comment_count, created_at, updated_at
) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, 0, ?, ?)
RETURNING id;
