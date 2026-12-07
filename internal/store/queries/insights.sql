-- name: CountActivity :one
-- What happened in [from, to): new ideas, votes, comments and members.
SELECT
    (SELECT COUNT(*) FROM posts WHERE merged_into_id IS NULL AND posts.created_at >= @from_ts AND posts.created_at < @to_ts) AS ideas,
    (SELECT COUNT(*) FROM votes WHERE votes.created_at >= @from_ts AND votes.created_at < @to_ts) AS votes,
    (SELECT COUNT(*) FROM comments WHERE comments.created_at >= @from_ts AND comments.created_at < @to_ts) AS comments,
    (SELECT COUNT(*) FROM users WHERE users.created_at >= @from_ts AND users.created_at < @to_ts) AS members;

-- name: WeeklyVoteCounts :many
SELECT CAST((created_at - @from_ts) / 604800 AS INTEGER) AS week, COUNT(*) AS n
FROM votes
WHERE created_at >= @from_ts AND created_at < @to_ts
GROUP BY 1;

-- name: WeeklyIdeaCounts :many
SELECT CAST((created_at - @from_ts) / 604800 AS INTEGER) AS week, COUNT(*) AS n
FROM posts
WHERE merged_into_id IS NULL AND created_at >= @from_ts AND created_at < @to_ts
GROUP BY 1;

-- name: ListPostResponses :many
SELECT id, response FROM posts WHERE response != '' AND id IN (sqlc.slice('ids'));
