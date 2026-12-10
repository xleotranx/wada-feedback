package service

import (
	"context"
	"sort"
	"time"
)

const postEventLimit = 100

type PostEvent struct {
	ID         int64     `json:"id"`
	Kind       string    `json:"kind"`
	FromStatus string    `json:"fromStatus,omitempty"`
	FromKind   string    `json:"fromKind,omitempty"`
	ToStatus   string    `json:"toStatus,omitempty"`
	ToKind     string    `json:"toKind,omitempty"`
	ActorName  string    `json:"actorName,omitempty"`
	CreatedAt  time.Time `json:"createdAt"`
}

type PostEventPage struct {
	Events  []PostEvent `json:"events"`
	HasMore bool        `json:"hasMore"`
}

func (s *Service) PostEvents(ctx context.Context, admin *User, id int64) (*PostEventPage, error) {
	if err := requireAdmin(admin); err != nil {
		return nil, err
	}
	if _, err := loadPostMeta(ctx, s.store.Queries, id); err != nil {
		return nil, err
	}
	rows, err := s.store.ListPostEvents(ctx, id, postEventLimit+1)
	if err != nil {
		return nil, err
	}
	hasMore := len(rows) > postEventLimit
	if hasMore {
		rows = rows[:postEventLimit]
	}
	out := make([]PostEvent, len(rows))
	for i, r := range rows {
		actor := r.ActorName
		if actor == "" && r.ActorID.Valid {
			actor = "Anonymous"
		}
		out[len(rows)-1-i] = PostEvent{
			ID: r.ID, Kind: r.Kind, FromStatus: r.FromStatus, FromKind: r.FromKind,
			ToStatus: r.ToStatus, ToKind: r.ToKind, ActorName: actor, CreatedAt: unix(r.CreatedAt),
		}
	}
	return &PostEventPage{Events: out, HasMore: hasMore}, nil
}

func medianSeconds(values []int64) float64 {
	if len(values) == 0 {
		return 0
	}
	sort.Slice(values, func(i, j int) bool { return values[i] < values[j] })
	mid := len(values) / 2
	if len(values)%2 == 0 {
		return float64(values[mid-1]+values[mid]) / 2
	}
	return float64(values[mid])
}
