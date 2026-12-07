package service

import (
	"context"
	"time"

	"wada-feedback/internal/store"
)

const (
	insightsPeriod = 30 * 24 * time.Hour
	insightsWeeks  = 12
	insightsTop    = 5
)

type InsightCounts struct {
	Ideas    int64 `json:"ideas"`
	Votes    int64 `json:"votes"`
	Comments int64 `json:"comments"`
	Members  int64 `json:"members"`
}

// Insights is the admin overview: the last 30 days against the 30 before,
// weekly trend, what is most wanted, and who has waited longest.
type Insights struct {
	Current  InsightCounts `json:"current"`
	Previous InsightCounts `json:"previous"`
	// Weeks are oldest first; WeekStarts[i] is the first day of week i.
	WeekStarts  []time.Time `json:"weekStarts"`
	WeeklyVotes []int64     `json:"weeklyVotes"`
	WeeklyIdeas []int64     `json:"weeklyIdeas"`
	TopOpen     []Post      `json:"topOpen"`
	Waiting     []Post      `json:"waiting"`
}

func (s *Service) Insights(ctx context.Context, admin *User) (*Insights, error) {
	if !admin.Admin() {
		return nil, ErrForbidden
	}
	now := s.Now()
	end := now.Unix()
	period := int64(insightsPeriod / time.Second)
	cur, err := s.store.ActivityBetween(ctx, end-period, end+1)
	if err != nil {
		return nil, err
	}
	prev, err := s.store.ActivityBetween(ctx, end-2*period, end-period)
	if err != nil {
		return nil, err
	}
	votes, ideas, err := s.store.WeeklyActivity(ctx, end+1, insightsWeeks)
	if err != nil {
		return nil, err
	}
	starts := make([]time.Time, insightsWeeks)
	for i := range starts {
		starts[i] = unix(end + 1 - int64(insightsWeeks-i)*7*86400)
	}
	top, err := s.store.ListPosts(ctx, store.ListParams{Sort: "top", StatusKinds: []string{string(KindOpen)}, Limit: insightsTop, ViewerID: admin.ID})
	if err != nil {
		return nil, err
	}
	waiting, err := s.store.WaitingIdeas(ctx, admin.ID, insightsTop)
	if err != nil {
		return nil, err
	}
	counts := func(c store.ActivityCounts) InsightCounts {
		return InsightCounts{Ideas: c.Ideas, Votes: c.Votes, Comments: c.Comments, Members: c.Members}
	}
	return &Insights{
		Current: counts(cur), Previous: counts(prev),
		WeekStarts: starts, WeeklyVotes: votes, WeeklyIdeas: ideas,
		TopOpen: fromSummaries(top), Waiting: fromSummaries(waiting),
	}, nil
}
