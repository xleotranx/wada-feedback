package service

import (
	"context"

	"wada-feedback/internal/store/db"
)

type VoteResult struct {
	Voted bool  `json:"voted"`
	Votes int64 `json:"votes"`
}

// ToggleVote adds the user's vote, or removes it if it already exists.
// The vote row and the denormalized counter change in one transaction.
func (s *Service) ToggleVote(ctx context.Context, u *User, postID int64) (*VoteResult, error) {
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
		res.Voted = delta == 1
		res.Votes, err = q.AddVoteCount(ctx, db.AddVoteCountParams{Delta: delta, ID: postID})
		return err
	})
	if err != nil {
		return nil, err
	}
	return &res, nil
}
