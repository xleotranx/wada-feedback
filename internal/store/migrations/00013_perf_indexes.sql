-- sort=new is a (created_at, id) keyset, and board filters combine it with
-- status/status_key/category. Give each combination a matching order index.
CREATE INDEX posts_category_votes ON posts (category_id, vote_count DESC, id DESC);
CREATE INDEX posts_category_created ON posts (category_id, created_at DESC, id DESC);
CREATE INDEX posts_category_updated ON posts (category_id, updated_at DESC, id DESC);
CREATE INDEX posts_status_created ON posts (status, created_at DESC, id DESC);
CREATE INDEX posts_status_key_created ON posts (status_key, created_at DESC, id DESC);

-- Hourly post limit and voted-activity read ordered ranges.
CREATE INDEX posts_author_created ON posts (author_id, created_at);
CREATE INDEX votes_user_created ON votes (user_id, created_at DESC);

-- Cleanup scans by expiry; there is no user filter to serve.
CREATE INDEX sessions_expires ON sessions (expires_at);
CREATE INDEX login_tokens_expires ON login_tokens (expires_at);

-- Superseded by the composites above, whose leading column is the same.
DROP INDEX IF EXISTS posts_category;
DROP INDEX IF EXISTS posts_author;
DROP INDEX IF EXISTS votes_user;
