package store

import "context"

// EditComment replaces a comment's text and stamps when it was edited.
func (s *Store) EditComment(ctx context.Context, id int64, body string, editedAt int64) error {
	_, err := s.DB.ExecContext(ctx, `UPDATE comments SET body = ?, edited_at = ? WHERE id = ?`, body, editedAt, id)
	return err
}

// CommentsEditedAt returns edit times for the post's edited comments with ids in [minID, maxID].
func (s *Store) CommentsEditedAt(ctx context.Context, postID, minID, maxID int64) (map[int64]int64, error) {
	rows, err := s.DB.QueryContext(ctx,
		`SELECT id, edited_at FROM comments WHERE post_id = ? AND id BETWEEN ? AND ? AND edited_at IS NOT NULL`,
		postID, minID, maxID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[int64]int64{}
	for rows.Next() {
		var id, at int64
		if err := rows.Scan(&id, &at); err != nil {
			return nil, err
		}
		out[id] = at
	}
	return out, rows.Err()
}
