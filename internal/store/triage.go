package store

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
)

type TriageCursor struct{ ID, UpdatedAt int64 }

type TriageParams struct {
	ViewerID, StaleBefore                             int64
	Limit                                             int
	NewAfter, NeedsReplyAfter, StaleAfter, ReadyAfter *TriageCursor
}

type Triage struct {
	New, NeedsReply, Stale, Ready                     []PostSummary
	NewNext, NeedsReplyNext, StaleNext, ReadyNext     *TriageCursor
	NewCount, NeedsReplyCount, StaleCount, ReadyCount int64
}

const (
	whereNew        = `p.status = 'open' AND p.response = '' AND p.comment_count = 0`
	whereNeedsReply = `p.status = 'open' AND p.response = '' AND p.comment_count > 0`
	whereStale      = `p.status IN ('planned', 'in_progress') AND p.updated_at < ?`
	whereReady      = `p.status = 'done' AND p.changelog_published_at IS NULL`
)

func (s *Store) triagePosts(ctx context.Context, q Queryer, viewerID int64, where, order string, whereArgs []any, limit int, cursor *TriageCursor, mode string) ([]PostSummary, error) {
	if cursor != nil {
		switch mode {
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
	var b strings.Builder
	var args []any
	appendPostSelect(&b, &args, viewerID, false)
	b.WriteString(` FROM posts p` + postJoins + ` WHERE p.merged_into_id IS NULL AND ` + where + ` ` + order + ` LIMIT ?`)
	args = append(append(args, whereArgs...), limit)
	return s.queryPosts(ctx, q, b.String(), args...)
}

func finishTriageSlice(posts []PostSummary, limit int, withUpdated bool) ([]PostSummary, *TriageCursor) {
	if len(posts) <= limit {
		return posts, nil
	}
	posts = posts[:limit]
	last := posts[len(posts)-1]
	if withUpdated {
		return posts, &TriageCursor{ID: last.ID, UpdatedAt: last.UpdatedAt}
	}
	return posts, &TriageCursor{ID: last.ID}
}

func (s *Store) Triage(ctx context.Context, p TriageParams) (*Triage, error) {
	tx, err := s.DB.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return nil, err
	}
	defer tx.Rollback() //nolint:errcheck
	t := &Triage{}
	fetch := p.Limit + 1
	if t.New, err = s.triagePosts(ctx, tx, p.ViewerID, whereNew, `ORDER BY p.id DESC`, nil, fetch, p.NewAfter, "id"); err != nil {
		return nil, err
	}
	if t.NeedsReply, err = s.triagePosts(ctx, tx, p.ViewerID, whereNeedsReply, `ORDER BY p.id DESC`, nil, fetch, p.NeedsReplyAfter, "id"); err != nil {
		return nil, err
	}
	if t.Stale, err = s.triagePosts(ctx, tx, p.ViewerID, whereStale, `ORDER BY p.updated_at ASC, p.id ASC`, []any{p.StaleBefore}, fetch, p.StaleAfter, "stale"); err != nil {
		return nil, err
	}
	if t.Ready, err = s.triagePosts(ctx, tx, p.ViewerID, whereReady, `ORDER BY p.updated_at DESC, p.id DESC`, nil, fetch, p.ReadyAfter, "ready"); err != nil {
		return nil, err
	}
	t.New, t.NewNext = finishTriageSlice(t.New, p.Limit, false)
	t.NeedsReply, t.NeedsReplyNext = finishTriageSlice(t.NeedsReply, p.Limit, false)
	t.Stale, t.StaleNext = finishTriageSlice(t.Stale, p.Limit, true)
	t.Ready, t.ReadyNext = finishTriageSlice(t.Ready, p.Limit, true)
	if err := tx.QueryRowContext(ctx, `SELECT
		(SELECT COUNT(*) FROM posts p WHERE p.merged_into_id IS NULL AND `+whereNew+`),
		(SELECT COUNT(*) FROM posts p WHERE p.merged_into_id IS NULL AND `+whereNeedsReply+`),
		(SELECT COUNT(*) FROM posts p WHERE p.merged_into_id IS NULL AND `+whereStale+`),
		(SELECT COUNT(*) FROM posts p WHERE p.merged_into_id IS NULL AND `+whereReady+`)`, p.StaleBefore).
		Scan(&t.NewCount, &t.NeedsReplyCount, &t.StaleCount, &t.ReadyCount); err != nil {
		return nil, err
	}
	return t, tx.Commit()
}

func (s *Store) TriageBucket(ctx context.Context, bucket string, viewerID, staleBefore int64, limit int, cursor *TriageCursor) (posts []PostSummary, count int64, next *TriageCursor, err error) {
	tx, err := s.DB.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return nil, 0, nil, err
	}
	defer tx.Rollback() //nolint:errcheck
	var where, order, mode string
	var whereArgs []any
	var withUpdated bool
	switch bucket {
	case "new":
		where, order, mode = whereNew, `ORDER BY p.id DESC`, "id"
	case "needsReply":
		where, order, mode = whereNeedsReply, `ORDER BY p.id DESC`, "id"
	case "stale":
		where, order, mode, whereArgs, withUpdated = whereStale, `ORDER BY p.updated_at ASC, p.id ASC`, "stale", []any{staleBefore}, true
	case "ready":
		where, order, mode, withUpdated = whereReady, `ORDER BY p.updated_at DESC, p.id DESC`, "ready", true
	default:
		return nil, 0, nil, fmt.Errorf("unknown triage bucket %q", bucket)
	}
	if posts, err = s.triagePosts(ctx, tx, viewerID, where, order, whereArgs, limit+1, cursor, mode); err != nil {
		return nil, 0, nil, err
	}
	posts, next = finishTriageSlice(posts, limit, withUpdated)
	if err = tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM posts p WHERE p.merged_into_id IS NULL AND `+where, whereArgs...).Scan(&count); err != nil {
		return nil, 0, nil, err
	}
	return posts, count, next, tx.Commit()
}
