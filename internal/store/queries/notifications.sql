-- name: InsertPostFollow :exec
INSERT INTO post_follows (post_id, user_id) VALUES (?, ?)
ON CONFLICT DO NOTHING;

-- name: DeletePostFollow :execrows
DELETE FROM post_follows WHERE post_id = ? AND user_id = ?;

-- name: CopyPostFollows :exec
INSERT INTO post_follows (post_id, user_id, created_at)
SELECT @target_id, post_follows.user_id, post_follows.created_at
FROM post_follows WHERE post_follows.post_id = @source_id
ON CONFLICT DO NOTHING;

-- name: DeletePostFollows :exec
DELETE FROM post_follows WHERE post_id = ?;

-- name: ListStatusNotificationUserIDs :many
SELECT DISTINCT u.id
FROM users u
WHERE u.id = (SELECT posts.author_id FROM posts WHERE posts.id = @post_id)
   OR u.id IN (SELECT votes.user_id FROM votes WHERE votes.post_id = @post_id)
   OR u.id IN (SELECT post_follows.user_id FROM post_follows WHERE post_follows.post_id = @post_id);

-- name: ListCommentNotificationUserIDs :many
SELECT DISTINCT u.id
FROM users u
WHERE u.id = (SELECT posts.author_id FROM posts WHERE posts.id = @post_id)
   OR u.id IN (SELECT comments.author_id FROM comments WHERE comments.post_id = @post_id)
   OR u.id IN (SELECT post_follows.user_id FROM post_follows WHERE post_follows.post_id = @post_id);

-- name: CreateNotification :exec
INSERT INTO notifications (user_id, post_id, comment_id, kind, status)
VALUES (?, ?, ?, ?, ?);

-- name: ListNotifications :many
SELECT
    n.id, n.kind, n.status, n.post_id, n.comment_id, n.read_at, n.created_at,
    p.title AS post_title,
    COALESCE(c.body, '') AS comment_body,
    COALESCE(u.name, '') AS comment_author,
    COALESCE(s.name, '') AS status_name,
    COALESCE(s.kind, '') AS status_kind
FROM notifications n
JOIN posts p ON p.id = n.post_id
LEFT JOIN comments c ON c.id = n.comment_id
LEFT JOIN users u ON u.id = c.author_id
LEFT JOIN statuses s ON s.slug = n.status
WHERE n.user_id = @user_id
  AND (CAST(@before AS INTEGER) = 0 OR n.id < @before)
ORDER BY n.created_at DESC, n.id DESC
LIMIT @lim;

-- name: CountUnreadNotifications :one
SELECT COUNT(*) FROM notifications WHERE user_id = ? AND read_at IS NULL;

-- name: MarkNotificationsRead :exec
UPDATE notifications SET read_at = unixepoch() WHERE user_id = ? AND read_at IS NULL;

-- name: DeleteCommentNotifications :exec
DELETE FROM notifications WHERE comment_id = ?;
