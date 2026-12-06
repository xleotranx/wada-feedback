-- Deleting a merge target must not silently resurrect its duplicates through
-- ON DELETE SET NULL. The service deletes the sources first; direct SQL is
-- stopped here.
CREATE TRIGGER posts_block_merged_target_delete
BEFORE DELETE ON posts
WHEN EXISTS (SELECT 1 FROM posts WHERE merged_into_id = OLD.id)
BEGIN
    SELECT RAISE(ABORT, 'cannot delete a post with merged duplicates');
END;
