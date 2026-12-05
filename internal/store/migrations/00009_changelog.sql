-- A shipped idea is public in the changelog only when an admin publishes it.
ALTER TABLE posts ADD COLUMN changelog_published_at INTEGER;
CREATE INDEX posts_changelog ON posts (changelog_published_at DESC, id DESC);
