package store

import "context"

// TriageCursor is the last row of a loaded page. New and Needs reply only use
// ID; Stale and Ready also need UpdatedAt because they order by it.
type TriageCursor struct {
	ID        int64
	UpdatedAt int64
}

type TriageParams struct {
	ViewerID        int64
	StaleBefore     int64
	Limit           int
	NewAfter        *TriageCursor
	NeedsReplyAfter *TriageCursor
	StaleAfter      *TriageCursor
	ReadyAfter      *TriageCursor
}

// Triage is the admin queue: four disjoint slices of posts that need a decision.
// Counts are separate from the slices because each slice is capped at the page limit.
type Triage struct {
	New        []PostSummary
	NeedsReply []PostSummary
	Stale      []PostSummary
	Ready      []PostSummary

	NewNext        *TriageCursor
	NeedsReplyNext *TriageCursor
	StaleNext      *TriageCursor
	ReadyNext      *TriageCursor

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

func (s *Store) triagePosts(ctx context.Context, viewerID int64, where, order string, whereArgs []any, limit int, cursor *TriageCursor, cursorMode string) ([]PostSummary, error) {
	if cursor != nil {
		switch cursorMode {
		case "id":
			where += ` AND p.id < ?`
			whereArgs = append(whereArgs, cursor.ID)
		case "stale":
			where += ` AND (p.updated_at > ? OR (p.updated_at = ? AND p.id > ?))`
			whereArgs = append(whereArgs, cursor.UpdatedAt, cursor.UpdatedAt, cursor.ID)
		case "ready":
			where += ` AND (p.updated_at < ? OR (p.updated_at = ? AND p.id < ?))`
			whereArgs = append(whereArgs, cursor.UpdatedAt, cursor.UpdatedAt, cursor.ID)
		}
	}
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

func triageNextID(posts []PostSummary, limit int) *TriageCursor {
	if len(posts) < limit || len(posts) == 0 {
		return nil
	}
	return &TriageCursor{ID: posts[len(posts)-1].ID}
}

func (s *Store) triageNextUpdated(ctx context.Context, posts []PostSummary, limit int) (*TriageCursor, error) {
	if len(posts) < limit || len(posts) == 0 {
		return nil, nil
	}
	id := posts[len(posts)-1].ID
	var updatedAt int64
	if err := s.DB.QueryRowContext(ctx, `SELECT updated_at FROM posts WHERE id = ?`, id).Scan(&updatedAt); err != nil {
		return nil, err
	}
	return &TriageCursor{ID: id, UpdatedAt: updatedAt}, nil
}

// Triage lists new ideas, unanswered discussions, stale planned work, and
// shipped ideas that still need a changelog entry. staleBefore is a Unix time.
func (s *Store) Triage(ctx context.Context, p TriageParams) (*Triage, error) {
	t := &Triage{}
	var err error

	if t.New, err = s.triagePosts(ctx, p.ViewerID, `p.status = 'open' AND p.response = '' AND p.comment_count = 0`, `ORDER BY p.id DESC`, nil, p.Limit, p.NewAfter, "id"); err != nil {
		return nil, err
	}
	if t.NeedsReply, err = s.triagePosts(ctx, p.ViewerID, `p.status = 'open' AND p.response = '' AND p.comment_count > 0`, `ORDER BY p.id DESC`, nil, p.Limit, p.NeedsReplyAfter, "id"); err != nil {
		return nil, err
	}
	if t.Stale, err = s.triagePosts(ctx, p.ViewerID, `p.status IN ('planned', 'in_progress') AND p.updated_at < ?`, `ORDER BY p.updated_at ASC, p.id ASC`, []any{p.StaleBefore}, p.Limit, p.StaleAfter, "stale"); err != nil {
		return nil, err
	}
	if t.Ready, err = s.triagePosts(ctx, p.ViewerID, `p.status = 'done' AND p.changelog_published_at IS NULL`, `ORDER BY p.updated_at DESC, p.id DESC`, nil, p.Limit, p.ReadyAfter, "ready"); err != nil {
		return nil, err
	}

	t.NewNext = triageNextID(t.New, p.Limit)
	t.NeedsReplyNext = triageNextID(t.NeedsReply, p.Limit)
	if t.StaleNext, err = s.triageNextUpdated(ctx, t.Stale, p.Limit); err != nil {
		return nil, err
	}
	if t.ReadyNext, err = s.triageNextUpdated(ctx, t.Ready, p.Limit); err != nil {
		return nil, err
	}

	if t.NewCount, err = s.triageCount(ctx, `p.status = 'open' AND p.response = '' AND p.comment_count = 0`); err != nil {
		return nil, err
	}
	if t.NeedsReplyCount, err = s.triageCount(ctx, `p.status = 'open' AND p.response = '' AND p.comment_count > 0`); err != nil {
		return nil, err
	}
	if t.StaleCount, err = s.triageCount(ctx, `p.status IN ('planned', 'in_progress') AND p.updated_at < ?`, p.StaleBefore); err != nil {
		return nil, err
	}
	if t.ReadyCount, err = s.triageCount(ctx, `p.status = 'done' AND p.changelog_published_at IS NULL`); err != nil {
		return nil, err
	}
	return t, nil
}
