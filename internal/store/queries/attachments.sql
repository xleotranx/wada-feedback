-- name: CreateAttachment :one
INSERT INTO attachments (uploader_id, filename, orig_name, mime, size_bytes, width, height)
VALUES (?, ?, ?, ?, ?, ?, ?)
RETURNING *;

-- name: GetAttachment :one
SELECT * FROM attachments WHERE id = ?;

-- name: ListPostAttachments :many
SELECT * FROM attachments WHERE post_id = ? ORDER BY id;

-- name: ListCommentAttachmentsBetween :many
SELECT a.*
FROM attachments a
JOIN comments c ON c.id = a.comment_id
WHERE c.post_id = @post_id AND c.id >= @min_id AND c.id <= @max_id
ORDER BY a.id;

-- name: AttachToPost :execrows
UPDATE attachments
SET post_id = ?
WHERE id = ? AND uploader_id = ? AND post_id IS NULL AND comment_id IS NULL;

-- name: AttachToComment :execrows
UPDATE attachments
SET comment_id = ?
WHERE id = ? AND uploader_id = ? AND post_id IS NULL AND comment_id IS NULL;

-- name: DeleteAttachment :exec
DELETE FROM attachments WHERE id = ?;

-- name: SumAttachmentBytes :one
SELECT CAST(COALESCE(SUM(size_bytes), 0) AS INTEGER) FROM attachments;

-- name: ListAttachmentFilenames :many
SELECT filename FROM attachments;

-- name: DeleteOrphanAttachment :execrows
DELETE FROM attachments
WHERE id = ? AND post_id IS NULL AND comment_id IS NULL;

-- name: DeletePostAttachment :execrows
DELETE FROM attachments WHERE id = ? AND post_id = ?;

-- name: ListOrphanAttachmentsBefore :many
SELECT id, filename FROM attachments
WHERE post_id IS NULL AND comment_id IS NULL AND created_at <= ?;

-- name: ListAttachmentFilenamesByPost :many
SELECT filename FROM attachments
WHERE attachments.post_id = ? OR attachments.comment_id IN (SELECT comments.id FROM comments WHERE comments.post_id = ?);

-- name: ListAttachmentFilenamesByComment :many
SELECT filename FROM attachments WHERE comment_id = ?;
