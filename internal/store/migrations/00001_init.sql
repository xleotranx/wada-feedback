CREATE TABLE users (
    id            INTEGER PRIMARY KEY,
    email         TEXT    NOT NULL UNIQUE COLLATE NOCASE,
    name          TEXT    NOT NULL DEFAULT '',
    role          TEXT    NOT NULL DEFAULT 'member' CHECK (role IN ('member', 'admin')),
    notify_status INTEGER NOT NULL DEFAULT 1,
    lang          TEXT    NOT NULL DEFAULT 'en',
    created_at    INTEGER NOT NULL DEFAULT (unixepoch())
);
CREATE INDEX users_created ON users (created_at);

CREATE TABLE categories (
    id         INTEGER PRIMARY KEY,
    slug       TEXT    NOT NULL UNIQUE,
    name       TEXT    NOT NULL,
    position   INTEGER NOT NULL DEFAULT 0,
    created_at INTEGER NOT NULL DEFAULT (unixepoch())
);
INSERT INTO categories (slug, name, position) VALUES
    ('idea', 'Idea', 0),
    ('bug', 'Problem / Bug', 1),
    ('question', 'Question', 2);

CREATE TABLE statuses (
    slug       TEXT    PRIMARY KEY,
    name       TEXT    NOT NULL,
    kind       TEXT    NOT NULL CHECK (kind IN ('open', 'planned', 'in_progress', 'done', 'declined')),
    position   INTEGER NOT NULL DEFAULT 0,
    post_count INTEGER NOT NULL DEFAULT 0
);
INSERT INTO statuses (slug, name, kind, position) VALUES
    ('open', '', 'open', 0),
    ('planned', '', 'planned', 0),
    ('in_progress', '', 'in_progress', 0),
    ('done', '', 'done', 0),
    ('declined', '', 'declined', 0);

CREATE TABLE site_settings (
    key   TEXT PRIMARY KEY,
    value TEXT NOT NULL
);

CREATE TABLE posts (
    id                     INTEGER PRIMARY KEY,
    author_id              INTEGER NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    category_id            INTEGER REFERENCES categories (id) ON DELETE SET NULL,
    merged_into_id         INTEGER REFERENCES posts (id) ON DELETE SET NULL,
    title                  TEXT    NOT NULL,
    body                   TEXT    NOT NULL DEFAULT '',
    status                 TEXT    NOT NULL DEFAULT 'open'
                           CHECK (status IN ('open', 'planned', 'in_progress', 'done', 'declined')),
    status_key             TEXT    REFERENCES statuses (slug),
    response               TEXT    NOT NULL DEFAULT '',
    response_by            INTEGER REFERENCES users (id) ON DELETE SET NULL,
    vote_count             INTEGER NOT NULL DEFAULT 0,
    comment_count          INTEGER NOT NULL DEFAULT 0,
    changelog_published_at INTEGER,
    created_at             INTEGER NOT NULL DEFAULT (unixepoch()),
    updated_at             INTEGER NOT NULL DEFAULT (unixepoch())
);

-- Partial indexes exclude merged duplicates so hot board/roadmap/triage scans stay compact.
CREATE INDEX posts_votes             ON posts (vote_count DESC, id DESC) WHERE merged_into_id IS NULL;
CREATE INDEX posts_created           ON posts (created_at DESC, id DESC) WHERE merged_into_id IS NULL;
CREATE INDEX posts_updated           ON posts (updated_at DESC, id DESC) WHERE merged_into_id IS NULL;
CREATE INDEX posts_status_votes_id   ON posts (status, vote_count DESC, id DESC) WHERE merged_into_id IS NULL;
CREATE INDEX posts_status_updated    ON posts (status, updated_at DESC, id DESC) WHERE merged_into_id IS NULL;
CREATE INDEX posts_status_created    ON posts (status, created_at DESC, id DESC) WHERE merged_into_id IS NULL;
CREATE INDEX posts_status_key_votes  ON posts (status_key, vote_count DESC, id DESC) WHERE merged_into_id IS NULL;
CREATE INDEX posts_status_key_created ON posts (status_key, created_at DESC, id DESC) WHERE merged_into_id IS NULL;
CREATE INDEX posts_category_votes    ON posts (category_id, vote_count DESC, id DESC) WHERE merged_into_id IS NULL;
CREATE INDEX posts_changelog         ON posts (changelog_published_at DESC, id DESC) WHERE changelog_published_at IS NOT NULL AND status = 'done' AND merged_into_id IS NULL;
CREATE INDEX posts_merged_into       ON posts (merged_into_id) WHERE merged_into_id IS NOT NULL;
CREATE INDEX posts_author_created    ON posts (author_id, created_at);
CREATE INDEX posts_triage_new        ON posts (id DESC) WHERE merged_into_id IS NULL AND status = 'open' AND response = '' AND comment_count = 0;
CREATE INDEX posts_triage_reply      ON posts (id DESC) WHERE merged_into_id IS NULL AND status = 'open' AND response = '' AND comment_count > 0;
CREATE INDEX posts_triage_stale      ON posts (updated_at ASC, id ASC) WHERE merged_into_id IS NULL AND status IN ('planned', 'in_progress');
CREATE INDEX posts_triage_ready      ON posts (updated_at DESC, id DESC) WHERE merged_into_id IS NULL AND status = 'done' AND changelog_published_at IS NULL;
CREATE INDEX posts_waiting           ON posts (created_at ASC, id ASC) WHERE merged_into_id IS NULL AND status = 'open' AND response = '';

CREATE TABLE votes (
    post_id    INTEGER NOT NULL REFERENCES posts (id) ON DELETE CASCADE,
    user_id    INTEGER NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    created_at INTEGER NOT NULL DEFAULT (unixepoch()),
    PRIMARY KEY (post_id, user_id)
);
CREATE INDEX votes_user_created ON votes (user_id, created_at DESC);
CREATE INDEX votes_created_post ON votes (created_at, post_id);

CREATE TABLE comments (
    id         INTEGER PRIMARY KEY,
    post_id    INTEGER NOT NULL REFERENCES posts (id) ON DELETE CASCADE,
    author_id  INTEGER NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    body       TEXT    NOT NULL,
    edited_at  INTEGER,
    created_at INTEGER NOT NULL DEFAULT (unixepoch())
);
CREATE INDEX comments_post_id ON comments (post_id, id DESC);
CREATE INDEX comments_created ON comments (created_at);

CREATE TABLE sessions (
    token_hash TEXT    PRIMARY KEY,
    user_id    INTEGER NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    expires_at INTEGER NOT NULL,
    created_at INTEGER NOT NULL DEFAULT (unixepoch())
);
CREATE INDEX sessions_user    ON sessions (user_id);
CREATE INDEX sessions_expires ON sessions (expires_at);

CREATE TABLE login_tokens (
    token_hash    TEXT    PRIMARY KEY,
    email         TEXT    NOT NULL COLLATE NOCASE,
    expires_at    INTEGER NOT NULL,
    used_at       INTEGER,
    lang          TEXT    NOT NULL DEFAULT 'en',
    intent_hash   TEXT,
    code_hash     TEXT,
    code_attempts INTEGER NOT NULL DEFAULT 0,
    created_at    INTEGER NOT NULL DEFAULT (unixepoch())
);
CREATE INDEX login_tokens_email   ON login_tokens (email, created_at);
CREATE INDEX login_tokens_expires ON login_tokens (expires_at);

CREATE TABLE login_code_failures (
    email        TEXT    PRIMARY KEY COLLATE NOCASE,
    failures     INTEGER NOT NULL DEFAULT 0,
    window_start INTEGER NOT NULL
);

CREATE TABLE attachments (
    id          INTEGER PRIMARY KEY AUTOINCREMENT,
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
CREATE INDEX attachments_post    ON attachments (post_id);
CREATE INDEX attachments_comment ON attachments (comment_id);
CREATE INDEX attachments_orphans ON attachments (created_at) WHERE post_id IS NULL AND comment_id IS NULL;

CREATE TABLE post_follows (
    post_id    INTEGER NOT NULL REFERENCES posts (id) ON DELETE CASCADE,
    user_id    INTEGER NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    created_at INTEGER NOT NULL DEFAULT (unixepoch()),
    PRIMARY KEY (post_id, user_id)
);
CREATE INDEX post_follows_user ON post_follows (user_id);

CREATE TABLE notifications (
    id         INTEGER PRIMARY KEY,
    user_id    INTEGER NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    post_id    INTEGER NOT NULL REFERENCES posts (id) ON DELETE CASCADE,
    comment_id INTEGER REFERENCES comments (id) ON DELETE SET NULL,
    kind       TEXT    NOT NULL CHECK (kind IN ('status', 'comment')),
    status     TEXT    NOT NULL DEFAULT '',
    read_at    INTEGER,
    created_at INTEGER NOT NULL DEFAULT (unixepoch())
);
CREATE INDEX notifications_user_id ON notifications (user_id, id DESC);
CREATE INDEX notifications_unread  ON notifications (user_id) WHERE read_at IS NULL;
CREATE INDEX notifications_post    ON notifications (post_id);
CREATE INDEX notifications_comment ON notifications (comment_id);

CREATE TABLE mail_outbox (
    id              INTEGER PRIMARY KEY AUTOINCREMENT,
    to_addr         TEXT    NOT NULL,
    subject         TEXT    NOT NULL,
    body            TEXT    NOT NULL,
    attempts        INTEGER NOT NULL DEFAULT 0,
    next_attempt_at INTEGER NOT NULL DEFAULT (unixepoch()),
    last_error      TEXT    NOT NULL DEFAULT '',
    created_at      INTEGER NOT NULL DEFAULT (unixepoch())
);
CREATE INDEX mail_outbox_due ON mail_outbox (next_attempt_at);

CREATE TABLE api_tokens (
    id           INTEGER PRIMARY KEY,
    name         TEXT    NOT NULL,
    token_hash   TEXT    NOT NULL UNIQUE,
    prefix       TEXT    NOT NULL,
    scope        TEXT    NOT NULL CHECK (scope IN ('read', 'write')),
    user_id      INTEGER NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    created_at   INTEGER NOT NULL DEFAULT (unixepoch()),
    last_used_at INTEGER,
    revoked_at   INTEGER
);

-- Full-text search over posts (external content table, kept in sync by triggers).
CREATE VIRTUAL TABLE posts_fts USING fts5 (
    title, body,
    content = 'posts', content_rowid = 'id',
    tokenize = 'porter unicode61 remove_diacritics 2'
);

CREATE TRIGGER posts_ai AFTER INSERT ON posts BEGIN
    INSERT INTO posts_fts (rowid, title, body) VALUES (new.id, new.title, new.body);
END;

CREATE TRIGGER posts_ad AFTER DELETE ON posts BEGIN
    INSERT INTO posts_fts (posts_fts, rowid, title, body) VALUES ('delete', old.id, old.title, old.body);
END;

CREATE TRIGGER posts_au AFTER UPDATE OF title, body ON posts BEGIN
    INSERT INTO posts_fts (posts_fts, rowid, title, body) VALUES ('delete', old.id, old.title, old.body);
    INSERT INTO posts_fts (rowid, title, body) VALUES (new.id, new.title, new.body);
END;

-- Enforce status/status_key consistency and prevent deleting a merged target directly.
CREATE TRIGGER posts_status_check_ins BEFORE INSERT ON posts
WHEN NEW.status_key IS NOT NULL AND NEW.status_key != ''
BEGIN
    SELECT RAISE(ABORT, 'status does not match status_key kind')
    WHERE NOT EXISTS (SELECT 1 FROM statuses WHERE slug = NEW.status_key AND kind = NEW.status);
END;

CREATE TRIGGER posts_status_check_upd BEFORE UPDATE OF status, status_key ON posts
WHEN NEW.status_key IS NOT NULL AND NEW.status_key != ''
BEGIN
    SELECT RAISE(ABORT, 'status does not match status_key kind')
    WHERE NOT EXISTS (SELECT 1 FROM statuses WHERE slug = NEW.status_key AND kind = NEW.status);
END;

CREATE TRIGGER posts_block_merged_target_delete BEFORE DELETE ON posts
WHEN EXISTS (SELECT 1 FROM posts WHERE merged_into_id = OLD.id)
BEGIN
    SELECT RAISE(ABORT, 'cannot delete a post with merged duplicates');
END;

-- Trigger-maintained visible post counts per status (eliminates full-table scans on ListStatuses).
CREATE TRIGGER posts_status_count_ai AFTER INSERT ON posts
WHEN NEW.merged_into_id IS NULL
BEGIN
    UPDATE statuses SET post_count = post_count + 1
    WHERE slug = COALESCE(NULLIF(NEW.status_key, ''), NEW.status);
END;

CREATE TRIGGER posts_status_count_ad AFTER DELETE ON posts
WHEN OLD.merged_into_id IS NULL
BEGIN
    UPDATE statuses SET post_count = post_count - 1
    WHERE slug = COALESCE(NULLIF(OLD.status_key, ''), OLD.status);
END;

CREATE TRIGGER posts_status_count_au AFTER UPDATE OF status, status_key, merged_into_id ON posts
BEGIN
    UPDATE statuses SET post_count = post_count - 1
    WHERE OLD.merged_into_id IS NULL AND slug = COALESCE(NULLIF(OLD.status_key, ''), OLD.status);
    UPDATE statuses SET post_count = post_count + 1
    WHERE NEW.merged_into_id IS NULL AND slug = COALESCE(NULLIF(NEW.status_key, ''), NEW.status);
END;
