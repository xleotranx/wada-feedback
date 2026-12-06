package service

import (
	"context"
	"math"

	"wada-feedback/internal/store/db"
)

type VoteResult struct {
	Voted bool  `json:"voted"`
	Votes int64 `json:"votes"`
}

// addVoteCount keeps a vote total inside int64. SQLite turns an overflowing
// UPDATE into REAL, which then fails the int64 scan; a legacy total can sit at
// the ceiling, so saturate instead of turning a vote into a 500.
func addVoteCount(ctx context.Context, q *db.Queries, id, current, delta int64) (int64, error) {
	if delta > 0 && current > math.MaxInt64-delta {
		delta = math.MaxInt64 - current
	}
	return q.AddVoteCount(ctx, db.AddVoteCountParams{Delta: delta, ID: id})
}

// removeMergedSourceVotes keeps a user's vote on the canonical idea only. A
// merge copies source votes to the target but leaves the source rows behind for
// its counter; without this cleanup, unvoting the target would still look voted
// through the hidden duplicate in activity and notifications.
func removeMergedSourceVotes(ctx context.Context, q *db.Queries, targetID, userID int64) error {
	sources, err := q.ListMergedSourceIDs(ctx, nullInt(targetID))
	if err != nil {
		return err
	}
	for _, sourceID := range sources {
		removed, err := q.DeleteVote(ctx, db.DeleteVoteParams{PostID: sourceID, UserID: userID})
		if err != nil {
			return err
		}
		if removed > 0 {
			if _, err := q.AddVoteCount(ctx, db.AddVoteCountParams{Delta: -removed, ID: sourceID}); err != nil {
				return err
			}
		}
	}
	return nil
}

// ToggleVote adds the user's vote, or removes it if it already exists.
// The vote row and the denormalized counter change in one transaction.
func (s *Service) ToggleVote(ctx context.Context, u *User, postID int64) (*VoteResult, error) {
	if u == nil {
		return nil, ErrUnauthorized
	}
	var res VoteResult
	err := s.store.Tx(ctx, func(q *db.Queries) error {
		meta, err := q.GetPostMeta(ctx, postID)
		if isNoRows(err) {
			return ErrPostNotFound
		}
		if err != nil {
			return err
		}
		if meta.MergedIntoID.Valid {
			return ErrPostMerged
		}
		if StatusKind(meta.Status).Closed() {
			return ErrPostClosed
		}
		removed, err := q.DeleteVote(ctx, db.DeleteVoteParams{PostID: postID, UserID: u.ID})
		if err != nil {
			return err
		}
		delta := int64(-1)
		if removed == 0 {
			if _, err := q.InsertVote(ctx, db.InsertVoteParams{PostID: postID, UserID: u.ID}); err != nil {
				return err
			}
			delta = 1
		}
		if err := removeMergedSourceVotes(ctx, q, postID, u.ID); err != nil {
			return err
		}
		res.Voted = delta == 1
		res.Votes, err = addVoteCount(ctx, q, postID, meta.VoteCount, delta)
		return err
	})
	if err != nil {
		return nil, err
	}
	return &res, nil
}
