-- name: ExportIdeas :many
-- Every visible idea (merged duplicates excluded), oldest first.
SELECT p.id, p.title, p.body,
    CAST(COALESCE(NULLIF(st.name, ''), p.status) AS TEXT) AS status,
    CAST(COALESCE(c.name, '') AS TEXT) AS category,
    p.vote_count,
    CAST(COALESCE(a.email, '') AS TEXT) AS author_email,
    CAST(COALESCE(a.name, '') AS TEXT) AS author_name,
    p.response, p.created_at
FROM posts p
LEFT JOIN users a ON a.id = p.author_id
LEFT JOIN categories c ON c.id = p.category_id
LEFT JOIN statuses st ON st.slug = p.status_key
WHERE p.merged_into_id IS NULL
ORDER BY p.created_at, p.id;

-- name: ExportComments :many
-- Comments on visible ideas, oldest first.
SELECT p.title AS post_title, cm.body,
    CAST(COALESCE(a.email, '') AS TEXT) AS author_email,
    CAST(COALESCE(a.name, '') AS TEXT) AS author_name,
    cm.created_at
FROM comments cm
JOIN posts p ON p.id = cm.post_id AND p.merged_into_id IS NULL
LEFT JOIN users a ON a.id = cm.author_id
ORDER BY cm.created_at, cm.id;

-- name: SitemapPosts :many
-- Visible ideas, most recently changed first.
SELECT id, title, updated_at FROM posts
WHERE merged_into_id IS NULL
ORDER BY updated_at DESC, id DESC
LIMIT ?;
