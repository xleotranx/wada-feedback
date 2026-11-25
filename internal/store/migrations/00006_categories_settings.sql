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

ALTER TABLE posts ADD COLUMN category_id INTEGER REFERENCES categories (id) ON DELETE SET NULL;
CREATE INDEX posts_category ON posts (category_id);

CREATE TABLE site_settings (
    key   TEXT PRIMARY KEY,
    value TEXT NOT NULL
);
