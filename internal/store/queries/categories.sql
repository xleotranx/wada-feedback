-- name: ListCategories :many
SELECT * FROM categories ORDER BY position, id;

-- name: GetCategory :one
SELECT * FROM categories WHERE id = ?;

-- name: GetCategoryBySlug :one
SELECT * FROM categories WHERE slug = ?;

-- name: CreateCategory :one
INSERT INTO categories (slug, name, position) VALUES (?, ?, ?)
RETURNING *;

-- name: UpdateCategory :one
UPDATE categories SET slug = ?, name = ?, position = ? WHERE id = ?
RETURNING *;

-- name: DeleteCategory :exec
DELETE FROM categories WHERE id = ?;
