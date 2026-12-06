-- Sessions get an absolute lifetime in addition to the sliding expiry.
ALTER TABLE sessions ADD COLUMN created_at INTEGER NOT NULL DEFAULT 0;
UPDATE sessions SET created_at = unixepoch() WHERE created_at = 0;

-- Magic links are bound to the browser that requested them.
ALTER TABLE login_tokens ADD COLUMN intent_hash TEXT;
