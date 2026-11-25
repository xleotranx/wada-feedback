-- name: ListSettings :many
SELECT key, value FROM site_settings;

-- name: UpsertSetting :exec
INSERT INTO site_settings (key, value) VALUES (?, ?)
ON CONFLICT(key) DO UPDATE SET value = excluded.value;
