-- Status filters read in vote order or ship order; include id so ties need no temp sort.
CREATE INDEX posts_status_votes_id ON posts (status, vote_count DESC, id DESC);
CREATE INDEX posts_status_updated ON posts (status, updated_at DESC, id DESC);
-- Unfiltered changelog order (sort=updated).
CREATE INDEX posts_updated ON posts (updated_at DESC, id DESC);
-- Superseded by posts_status_votes_id (its prefix), so stop maintaining both.
DROP INDEX IF EXISTS posts_status_votes;
