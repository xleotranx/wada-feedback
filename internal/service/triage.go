package service

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"

	"wada-feedback/internal/store"
)

const (
	triageLimit = 25
	staleAfter  = 14 * 24 * time.Hour
)

type TriageBucket struct {
	Count int64  `json:"count"`
	Posts []Post `json:"posts"`
	Next  string `json:"next,omitempty"`
}

type TriagePage struct {
	New        TriageBucket `json:"new"`
	NeedsReply TriageBucket `json:"needsReply"`
	Stale      TriageBucket `json:"stale"`
	Ready      TriageBucket `json:"ready"`
}

type TriageQuery struct {
	New        string
	NeedsReply string
	Stale      string
	Ready      string
}

func triageBucket(posts []store.PostSummary, count int64, next string) TriageBucket {
	return TriageBucket{Count: count, Posts: fromSummaries(posts), Next: next}
}

func parseTriageCursor(bucket, raw string) (*store.TriageCursor, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil, nil
	}
	parts := strings.Split(raw, ":")
	if len(parts) != 3 || parts[0] != bucket {
		return nil, invalid("invalid_cursor", "Invalid triage cursor.")
	}
	updatedAt, err := strconv.ParseInt(parts[1], 10, 64)
	if err != nil || updatedAt < 0 {
		return nil, invalid("invalid_cursor", "Invalid triage cursor.")
	}
	id, err := strconv.ParseInt(parts[2], 10, 64)
	if err != nil || id <= 0 {
		return nil, invalid("invalid_cursor", "Invalid triage cursor.")
	}
	return &store.TriageCursor{ID: id, UpdatedAt: updatedAt}, nil
}

func encodeTriageCursor(bucket string, cursor *store.TriageCursor) string {
	if cursor == nil {
		return ""
	}
	return fmt.Sprintf("%s:%d:%d", bucket, cursor.UpdatedAt, cursor.ID)
}

// Triage is the admin queue's first page. TriagePage carries cursors for "load more".
func (s *Service) Triage(ctx context.Context, admin *User) (*TriagePage, error) {
	return s.TriagePage(ctx, admin, TriageQuery{})
}

func (s *Service) TriagePage(ctx context.Context, admin *User, q TriageQuery) (*TriagePage, error) {
	if !admin.Admin() {
		return nil, ErrForbidden
	}
	newCursor, err := parseTriageCursor("new", q.New)
	if err != nil {
		return nil, err
	}
	needsReplyCursor, err := parseTriageCursor("needsReply", q.NeedsReply)
	if err != nil {
		return nil, err
	}
	staleCursor, err := parseTriageCursor("stale", q.Stale)
	if err != nil {
		return nil, err
	}
	readyCursor, err := parseTriageCursor("ready", q.Ready)
	if err != nil {
		return nil, err
	}

	tr, err := s.store.Triage(ctx, store.TriageParams{
		ViewerID:        admin.ID,
		StaleBefore:     s.Now().Add(-staleAfter).Unix(),
		Limit:           triageLimit,
		NewAfter:        newCursor,
		NeedsReplyAfter: needsReplyCursor,
		StaleAfter:      staleCursor,
		ReadyAfter:      readyCursor,
	})
	if err != nil {
		return nil, err
	}
	return &TriagePage{
		New:        triageBucket(tr.New, tr.NewCount, encodeTriageCursor("new", tr.NewNext)),
		NeedsReply: triageBucket(tr.NeedsReply, tr.NeedsReplyCount, encodeTriageCursor("needsReply", tr.NeedsReplyNext)),
		Stale:      triageBucket(tr.Stale, tr.StaleCount, encodeTriageCursor("stale", tr.StaleNext)),
		Ready:      triageBucket(tr.Ready, tr.ReadyCount, encodeTriageCursor("ready", tr.ReadyNext)),
	}, nil
}

// TriageOne returns one bucket page. The handler uses it for "load more".
func (s *Service) TriageOne(ctx context.Context, admin *User, bucket, cursor string) (*TriageBucket, error) {
	var q TriageQuery
	switch bucket {
	case "new":
		q.New = cursor
	case "needsReply":
		q.NeedsReply = cursor
	case "stale":
		q.Stale = cursor
	case "ready":
		q.Ready = cursor
	default:
		return nil, invalid("invalid_bucket", "Unknown triage bucket.")
	}
	// shortcut: a one-bucket page still queries all four; split store.Triage if that becomes hot.
	page, err := s.TriagePage(ctx, admin, q)
	if err != nil {
		return nil, err
	}
	switch bucket {
	case "new":
		return &page.New, nil
	case "needsReply":
		return &page.NeedsReply, nil
	case "stale":
		return &page.Stale, nil
	default:
		return &page.Ready, nil
	}
}

const maxBulkIDs = 100

// BulkStatusResult reports a bulk status change, one idea at a time.
type BulkStatusResult struct {
	Updated  []int64 `json:"updated"`
	Failed   []int64 `json:"failed"`
	Notified int     `json:"notified"`
}

// BulkSetStatus moves several ideas to one status. Each keeps its official
// response, and each move notifies exactly like a single save would. A failure
// on one idea (deleted, merged meanwhile) never stops the rest.
func (s *Service) BulkSetStatus(ctx context.Context, admin *User, ids []int64, status Status) (*BulkStatusResult, error) {
	if !admin.Admin() {
		return nil, ErrForbidden
	}
	ids = dedupeIDs(ids)
	if len(ids) == 0 {
		return nil, invalid("invalid_ids", "Choose at least one idea.")
	}
	if len(ids) > maxBulkIDs {
		return nil, invalid("invalid_ids", fmt.Sprintf("Choose at most %d ideas at a time.", maxBulkIDs))
	}
	if _, err := s.store.GetStatus(ctx, string(status)); isNoRows(err) {
		return nil, invalid("invalid_status", "Unknown status.")
	} else if err != nil {
		return nil, err
	}
	res := &BulkStatusResult{Updated: []int64{}, Failed: []int64{}}
	for _, id := range ids {
		p, err := s.GetPost(ctx, admin, id)
		if err == nil {
			var rep NotifyReport
			_, rep, err = s.UpdateStatus(ctx, admin, id, StatusUpdate{Status: status, Response: p.Response})
			res.Notified += rep.Notified
		}
		if err != nil {
			s.log.Warn("bulk status: idea skipped", "post_id", id, "err", err)
			res.Failed = append(res.Failed, id)
			continue
		}
		res.Updated = append(res.Updated, id)
	}
	return res, nil
}
