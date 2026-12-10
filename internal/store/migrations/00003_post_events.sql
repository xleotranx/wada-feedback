CREATE TABLE post_events (
    id          INTEGER PRIMARY KEY,
    post_id     INTEGER NOT NULL REFERENCES posts (id) ON DELETE CASCADE,
    actor_id    INTEGER REFERENCES users (id) ON DELETE SET NULL,
    kind        TEXT    NOT NULL CHECK (kind IN ('created', 'status', 'status_moved', 'response', 'response_cleared', 'changelog', 'merge')),
    from_status TEXT    NOT NULL DEFAULT '',
    from_kind   TEXT    NOT NULL DEFAULT '',
    to_status   TEXT    NOT NULL DEFAULT '',
    to_kind     TEXT    NOT NULL DEFAULT '',
    created_at  INTEGER NOT NULL DEFAULT (unixepoch())
);

CREATE INDEX post_events_post ON post_events (post_id, id);
CREATE INDEX post_events_kind ON post_events (kind, to_kind, post_id, id);
CREATE INDEX post_events_post_kind ON post_events (post_id, kind, to_kind, id);

-- Only reconstruct what is accurate: when each existing idea was created.
-- Do not claim its current status: that status may be years newer.
INSERT INTO post_events (post_id, actor_id, kind, to_status, to_kind, created_at)
SELECT id, author_id, 'created', '', '', created_at FROM posts;

-- The published timestamp is real, so it is safe to backfill.
INSERT INTO post_events (post_id, kind, to_status, created_at)
SELECT id, 'changelog', 'published', changelog_published_at
FROM posts WHERE changelog_published_at IS NOT NULL;
