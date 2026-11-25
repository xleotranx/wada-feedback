CREATE TABLE attachments (
    id          INTEGER PRIMARY KEY,
    post_id     INTEGER REFERENCES posts (id) ON DELETE CASCADE,
    comment_id  INTEGER REFERENCES comments (id) ON DELETE CASCADE,
    uploader_id INTEGER NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    filename    TEXT    NOT NULL UNIQUE,
    orig_name   TEXT    NOT NULL DEFAULT '',
    mime        TEXT    NOT NULL,
    size_bytes  INTEGER NOT NULL,
    width       INTEGER NOT NULL,
    height      INTEGER NOT NULL,
    created_at  INTEGER NOT NULL DEFAULT (unixepoch()),
    CHECK (NOT (post_id IS NOT NULL AND comment_id IS NOT NULL))
);
CREATE INDEX attachments_post ON attachments (post_id);
CREATE INDEX attachments_comment ON attachments (comment_id);
CREATE INDEX attachments_orphans ON attachments (created_at) WHERE post_id IS NULL AND comment_id IS NULL;
