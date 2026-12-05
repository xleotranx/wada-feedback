package service

import (
	"context"
	"time"

	"wada-feedback/internal/store"
)

const (
	triageLimit = 50
	staleAfter  = 14 * 24 * time.Hour
)

type TriageBucket struct {
	Count int64  `json:"count"`
	Posts []Post `json:"posts"`
}

type TriagePage struct {
	New        TriageBucket `json:"new"`
	NeedsReply TriageBucket `json:"needsReply"`
	Stale      TriageBucket `json:"stale"`
	Ready      TriageBucket `json:"ready"`
}

func triageBucket(posts []store.PostSummary, count int64) TriageBucket {
	return TriageBucket{Count: count, Posts: fromSummaries(posts)}
}

// Triage is the admin queue. Each list is capped; the count is the total.
func (s *Service) Triage(ctx context.Context, admin *User) (*TriagePage, error) {
	if !admin.Admin() {
		return nil, ErrForbidden
	}
	tr, err := s.store.Triage(ctx, admin.ID, s.Now().Add(-staleAfter).Unix(), triageLimit)
	if err != nil {
		return nil, err
	}
	return &TriagePage{
		New:        triageBucket(tr.New, tr.NewCount),
		NeedsReply: triageBucket(tr.NeedsReply, tr.NeedsReplyCount),
		Stale:      triageBucket(tr.Stale, tr.StaleCount),
		Ready:      triageBucket(tr.Ready, tr.ReadyCount),
	}, nil
}
