-- Cascading deletes from posts/comments look up notifications by these columns.
CREATE INDEX notifications_post ON notifications (post_id);
CREATE INDEX notifications_comment ON notifications (comment_id);
