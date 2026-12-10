CREATE TABLE post_submissions (
    actor_id INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    submission_id TEXT NOT NULL,
    post_id INTEGER REFERENCES posts(id) ON DELETE SET NULL,
    PRIMARY KEY (actor_id, submission_id)
);

CREATE INDEX post_submissions_post ON post_submissions(post_id);
