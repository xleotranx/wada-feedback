package service

import (
	"context"
	"fmt"
	"time"

	"wada-feedback/internal/store/db"
)

const maxCommentLen = 2000

type Comment struct {
	ID        int64     `json:"id"`
	PostID    int64     `json:"postId"`
	Body      string    `json:"body"`
	Author    Author    `json:"author"`
	CreatedAt time.Time `json:"createdAt"`
}

func (s *Service) ListComments(ctx context.Context, postID int64) ([]Comment, error) {
	if _, err := s.store.GetPostMeta(ctx, postID); err != nil {
		if isNoRows(err) {
			return nil, ErrPostNotFound
		}
		return nil, err
	}
	rows, err := s.store.ListComments(ctx, postID)
	if err != nil {
		return nil, err
	}
	out := make([]Comment, len(rows))
	for i, r := range rows {
		out[i] = Comment{
			ID: r.ID, PostID: r.PostID, Body: r.Body, CreatedAt: unix(r.CreatedAt),
			Author: Author{ID: r.AuthorID, Name: displayName(r.AuthorName), IsAdmin: r.AuthorRole == "admin"},
		}
	}
	return out, nil
}

func (s *Service) CreateComment(ctx context.Context, u *User, postID int64, body string) (*Comment, error) {
	body = cleanText(body)
	if n := runeLen(body); n < 1 || n > maxCommentLen {
		return nil, invalid("invalid_comment", fmt.Sprintf("Comments need between 1 and %d characters.", maxCommentLen))
	}
	var c db.Comment
	err := s.store.Tx(ctx, func(q *db.Queries) error {
		meta, err := q.GetPostMeta(ctx, postID)
		if isNoRows(err) {
			return ErrPostNotFound
		}
		if err != nil {
			return err
		}
		if Status(meta.Status).Closed() && !u.Admin() {
			return ErrPostClosed
		}
		if c, err = q.CreateComment(ctx, db.CreateCommentParams{PostID: postID, AuthorID: u.ID, Body: body}); err != nil {
			return err
		}
		return q.AddCommentCount(ctx, db.AddCommentCountParams{Delta: 1, ID: postID})
	})
	if err != nil {
		return nil, err
	}
	return &Comment{
		ID: c.ID, PostID: c.PostID, Body: c.Body, CreatedAt: unix(c.CreatedAt),
		Author: Author{ID: u.ID, Name: displayName(u.Name), IsAdmin: u.IsAdmin},
	}, nil
}

// DeleteComment lets authors remove their own comments and admins remove any.
func (s *Service) DeleteComment(ctx context.Context, u *User, id int64) error {
	return s.store.Tx(ctx, func(q *db.Queries) error {
		c, err := q.GetComment(ctx, id)
		if isNoRows(err) {
			return ErrCommentGone
		}
		if err != nil {
			return err
		}
		if c.AuthorID != u.ID && !u.Admin() {
			return ErrForbidden
		}
		if err := q.DeleteComment(ctx, id); err != nil {
			return err
		}
		return q.AddCommentCount(ctx, db.AddCommentCountParams{Delta: -1, ID: c.PostID})
	})
}
