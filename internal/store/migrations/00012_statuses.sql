-- Statuses are named stages. The kind is the fixed behavior (open, planned,
-- in progress, done, declined); only the name is editable. posts.status keeps
-- the kind so existing filters stay fast, and status_key picks the named status.
CREATE TABLE statuses (
    slug     TEXT    PRIMARY KEY,
    name     TEXT    NOT NULL,
    kind     TEXT    NOT NULL CHECK (kind IN ('open', 'planned', 'in_progress', 'done', 'declined')),
    position INTEGER NOT NULL DEFAULT 0
);

-- An empty name means "use the built-in label for this kind", so the five
-- defaults follow the UI/email language until an admin renames them.
INSERT INTO statuses (slug, name, kind, position) VALUES
    ('open', '', 'open', 0),
    ('planned', '', 'planned', 0),
    ('in_progress', '', 'in_progress', 0),
    ('done', '', 'done', 0),
    ('declined', '', 'declined', 0);

-- Nullable because SQLite cannot add a NOT NULL foreign-key column to a
-- populated table. Every write through the service sets it.
ALTER TABLE posts ADD COLUMN status_key TEXT REFERENCES statuses (slug);
UPDATE posts SET status_key = status;

CREATE INDEX posts_status_key_votes ON posts (status_key, vote_count DESC, id DESC);
CREATE INDEX posts_status_key_updated ON posts (status_key, updated_at DESC, id DESC);
