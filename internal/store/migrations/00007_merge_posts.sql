ALTER TABLE posts ADD COLUMN merged_into_id INTEGER REFERENCES posts (id) ON DELETE SET NULL;
CREATE INDEX posts_merged_into ON posts (merged_into_id);
