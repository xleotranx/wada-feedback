package store

import (
	"context"
	"database/sql"
)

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
	p.category_id, COALESCE(c.slug, ''), COALESCE(c.name, ''), p.updated_at
	FROM posts p
	JOIN users a ON a.id = p.author_id
	LEFT JOIN categories c ON c.id = p.category_id
	LEFT JOIN statuses st ON st.slug = p.status_key
	WHERE p.merged_into_id IS NULL`

func (s *Store) triagePosts(ctx context.Context, q queryer, viewerID int64, where, order string, whereArgs []any, limit int, cursor *TriageCursor, cursorMode string) ([]PostSummary, error) {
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
	return s.queryPosts(ctx, q, triagePosts+` AND `+where+` `+order+` LIMIT ?`, args...)
}

func (s *Store) triageCount(ctx context.Context, q queryer, where string, args ...any) (int64, error) {
	var n int64
	err := q.QueryRowContext(ctx, `SELECT COUNT(*) FROM posts p WHERE p.merged_into_id IS NULL AND `+where, args...).Scan(&n)
	return n, err
}

// trimTriage drops the look-ahead row and reports whether another page exists.
func trimTriage(posts []PostSummary, limit int) ([]PostSummary, bool) {
	if len(posts) > limit {
		return posts[:limit], true
	}
	return posts, false
}

func triageNextID(posts []PostSummary, more bool) *TriageCursor {
	if !more || len(posts) == 0 {
		return nil
	}
	return &TriageCursor{ID: posts[len(posts)-1].ID}
}

func triageNextUpdated(posts []PostSummary, more bool) *TriageCursor {
	if !more || len(posts) == 0 {
		return nil
	}
	last := posts[len(posts)-1]
	return &TriageCursor{ID: last.ID, UpdatedAt: last.UpdatedAt}
}

// Triage reads the queue in one snapshot so its counts match the page slices
// even while admins are moving posts.
func (s *Store) Triage(ctx context.Context, p TriageParams) (*Triage, error) {
	tx, err := s.DB.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return nil, err
	}
	defer tx.Rollback() //nolint:errcheck // no-op after commit
	t, err := s.triage(ctx, tx, p)
	if err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return t, nil
}

// Triage lists new ideas, unanswered discussions, stale planned work, and
// shipped ideas that still need a changelog entry. staleBefore is a Unix time.
func (s *Store) triage(ctx context.Context, q queryer, p TriageParams) (*Triage, error) {
	t := &Triage{}
	// Fetch one look-ahead row so a full page of exactly limit rows does not
	// advertise another page that turns out empty.
	fetch := p.Limit + 1
	var err error

	if t.New, err = s.triagePosts(ctx, q, p.ViewerID, `p.status = 'open' AND p.response = '' AND p.comment_count = 0`, `ORDER BY p.id DESC`, nil, fetch, p.NewAfter, "id"); err != nil {
		return nil, err
	}
	if t.NeedsReply, err = s.triagePosts(ctx, q, p.ViewerID, `p.status = 'open' AND p.response = '' AND p.comment_count > 0`, `ORDER BY p.id DESC`, nil, fetch, p.NeedsReplyAfter, "id"); err != nil {
		return nil, err
	}
	if t.Stale, err = s.triagePosts(ctx, q, p.ViewerID, `p.status IN ('planned', 'in_progress') AND p.updated_at < ?`, `ORDER BY p.updated_at ASC, p.id ASC`, []any{p.StaleBefore}, fetch, p.StaleAfter, "stale"); err != nil {
		return nil, err
	}
	if t.Ready, err = s.triagePosts(ctx, q, p.ViewerID, `p.status = 'done' AND p.changelog_published_at IS NULL`, `ORDER BY p.updated_at DESC, p.id DESC`, nil, fetch, p.ReadyAfter, "ready"); err != nil {
		return nil, err
	}

	var more bool
	t.New, more = trimTriage(t.New, p.Limit)
	t.NewNext = triageNextID(t.New, more)
	t.NeedsReply, more = trimTriage(t.NeedsReply, p.Limit)
	t.NeedsReplyNext = triageNextID(t.NeedsReply, more)
	t.Stale, more = trimTriage(t.Stale, p.Limit)
	t.StaleNext = triageNextUpdated(t.Stale, more)
	t.Ready, more = trimTriage(t.Ready, p.Limit)
	t.ReadyNext = triageNextUpdated(t.Ready, more)

	if t.NewCount, err = s.triageCount(ctx, q, `p.status = 'open' AND p.response = '' AND p.comment_count = 0`); err != nil {
		return nil, err
	}
	if t.NeedsReplyCount, err = s.triageCount(ctx, q, `p.status = 'open' AND p.response = '' AND p.comment_count > 0`); err != nil {
		return nil, err
	}
	if t.StaleCount, err = s.triageCount(ctx, q, `p.status IN ('planned', 'in_progress') AND p.updated_at < ?`, p.StaleBefore); err != nil {
		return nil, err
	}
	if t.ReadyCount, err = s.triageCount(ctx, q, `p.status = 'done' AND p.changelog_published_at IS NULL`); err != nil {
		return nil, err
	}
	return t, nil
}
