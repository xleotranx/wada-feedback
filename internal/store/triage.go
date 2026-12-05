package store

import "context"

// Triage is the admin queue: four disjoint slices of posts that need a decision.
// Counts are separate from the slices because each slice is capped at the page limit.
type Triage struct {
	New        []PostSummary
	NeedsReply []PostSummary
	Stale      []PostSummary
	Ready      []PostSummary

	NewCount        int64
	NeedsReplyCount int64
	StaleCount      int64
	ReadyCount      int64
}

const triagePosts = `SELECT p.id, p.title, COALESCE(p.status_key, p.status), COALESCE(st.name, ''), p.status,
	p.vote_count, p.comment_count, p.created_at,
	COALESCE(a.name, ''),
	EXISTS (SELECT 1 FROM votes v WHERE v.post_id = p.id AND v.user_id = ?),
	p.category_id, COALESCE(c.slug, ''), COALESCE(c.name, '')
	FROM posts p
	JOIN users a ON a.id = p.author_id
	LEFT JOIN categories c ON c.id = p.category_id
	LEFT JOIN statuses st ON st.slug = p.status_key
	WHERE p.merged_into_id IS NULL`

func (s *Store) triagePosts(ctx context.Context, viewerID int64, where, order string, whereArgs []any, limit int) ([]PostSummary, error) {
	args := make([]any, 0, len(whereArgs)+2)
	args = append(args, viewerID)
	args = append(args, whereArgs...)
	args = append(args, limit)
	return s.queryPosts(ctx, triagePosts+` AND `+where+` `+order+` LIMIT ?`, args...)
}

func (s *Store) triageCount(ctx context.Context, where string, args ...any) (int64, error) {
	var n int64
	err := s.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM posts p WHERE p.merged_into_id IS NULL AND `+where, args...).Scan(&n)
	return n, err
}

// Triage lists new ideas, unanswered discussions, stale planned work, and
// shipped ideas that still need a changelog entry. staleBefore is a Unix time.
func (s *Store) Triage(ctx context.Context, viewerID, staleBefore int64, limit int) (*Triage, error) {
	t := &Triage{}
	var err error

	if t.New, err = s.triagePosts(ctx, viewerID, `p.status = 'open' AND p.response = '' AND p.comment_count = 0`, `ORDER BY p.id DESC`, nil, limit); err != nil {
		return nil, err
	}
	if t.NeedsReply, err = s.triagePosts(ctx, viewerID, `p.status = 'open' AND p.response = '' AND p.comment_count > 0`, `ORDER BY p.id DESC`, nil, limit); err != nil {
		return nil, err
	}
	if t.Stale, err = s.triagePosts(ctx, viewerID, `p.status IN ('planned', 'in_progress') AND p.updated_at < ?`, `ORDER BY p.updated_at ASC, p.id ASC`, []any{staleBefore}, limit); err != nil {
		return nil, err
	}
	if t.Ready, err = s.triagePosts(ctx, viewerID, `p.status = 'done' AND p.changelog_published_at IS NULL`, `ORDER BY p.updated_at DESC, p.id DESC`, nil, limit); err != nil {
		return nil, err
	}

	if t.NewCount, err = s.triageCount(ctx, `p.status = 'open' AND p.response = '' AND p.comment_count = 0`); err != nil {
		return nil, err
	}
	if t.NeedsReplyCount, err = s.triageCount(ctx, `p.status = 'open' AND p.response = '' AND p.comment_count > 0`); err != nil {
		return nil, err
	}
	if t.StaleCount, err = s.triageCount(ctx, `p.status IN ('planned', 'in_progress') AND p.updated_at < ?`, staleBefore); err != nil {
		return nil, err
	}
	if t.ReadyCount, err = s.triageCount(ctx, `p.status = 'done' AND p.changelog_published_at IS NULL`); err != nil {
		return nil, err
	}
	return t, nil
}
