package service

import (
	"context"
	"time"

	"wada-feedback/internal/store/db"
)

type FollowResult struct {
	Following bool `json:"following"`
}

type Notification struct {
	ID            int64     `json:"id"`
	Kind          string    `json:"kind"` // status | comment
	Status        Status    `json:"status,omitempty"`
	PostID        int64     `json:"postId"`
	PostSlug      string    `json:"postSlug"`
	PostTitle     string    `json:"postTitle"`
	CommentID     int64     `json:"commentId,omitempty"`
	CommentBody   string    `json:"commentBody,omitempty"`
	CommentAuthor string    `json:"commentAuthor,omitempty"`
	Read          bool      `json:"read"`
	CreatedAt     time.Time `json:"createdAt"`
}

type NotificationPage struct {
	Notifications []Notification `json:"notifications"`
	Unread        int64          `json:"unread"`
}

// ToggleFollow follows an idea without voting, or unfollows it. The two
// statements share a transaction so two quick taps cannot end up following.
func (s *Service) ToggleFollow(ctx context.Context, u *User, postID int64) (*FollowResult, error) {
	following := false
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
		removed, err := q.DeletePostFollow(ctx, db.DeletePostFollowParams{PostID: postID, UserID: u.ID})
		if err != nil {
			return err
		}
		if removed > 0 {
			return nil
		}
		following = true
		return q.InsertPostFollow(ctx, db.InsertPostFollowParams{PostID: postID, UserID: u.ID})
	})
	if err != nil {
		return nil, err
	}
	return &FollowResult{Following: following}, nil
}

func (s *Service) Notifications(ctx context.Context, u *User) (*NotificationPage, error) {
	rows, err := s.store.ListNotifications(ctx, u.ID)
	if err != nil {
		return nil, err
	}
	unread, err := s.store.CountUnreadNotifications(ctx, u.ID)
	if err != nil {
		return nil, err
	}
	out := make([]Notification, 0, len(rows))
	for _, r := range rows {
		n := Notification{
			ID: r.ID, Kind: r.Kind, Status: Status(r.Status), PostID: r.PostID,
			PostSlug: Slug(r.PostTitle), PostTitle: r.PostTitle,
			CommentBody: r.CommentBody, CommentAuthor: r.CommentAuthor,
			Read: r.ReadAt.Valid, CreatedAt: unix(r.CreatedAt),
		}
		if r.CommentID.Valid {
			n.CommentID = r.CommentID.Int64
		}
		out = append(out, n)
	}
	return &NotificationPage{Notifications: out, Unread: unread}, nil
}

func (s *Service) MarkNotificationsRead(ctx context.Context, u *User) error {
	return s.store.MarkNotificationsRead(ctx, u.ID)
}

// createStatusNotifications mirrors the status-email audience in the in-app inbox.
func (s *Service) createStatusNotifications(ctx context.Context, actor *User, postID int64, status Status) {
	ids, err := s.store.ListStatusNotificationUserIDs(ctx, postID)
	if err != nil {
		s.log.Error("list status notification users", "post", postID, "err", err)
		return
	}
	for _, id := range ids {
		if id == actor.ID {
			continue
		}
		if err := s.store.CreateNotification(ctx, db.CreateNotificationParams{
			UserID: id, PostID: postID, Kind: "status", Status: string(status),
		}); err != nil {
			s.log.Error("create status notification", "post", postID, "user", id, "err", err)
			return
		}
	}
}

// createCommentNotifications tells the author, past commenters, and followers.
func (s *Service) createCommentNotifications(ctx context.Context, actor *User, postID, commentID int64) {
	ids, err := s.store.ListCommentNotificationUserIDs(ctx, postID)
	if err != nil {
		s.log.Error("list comment notification users", "post", postID, "err", err)
		return
	}
	for _, id := range ids {
		if id == actor.ID {
			continue
		}
		if err := s.store.CreateNotification(ctx, db.CreateNotificationParams{
			UserID: id, PostID: postID, CommentID: nullInt(commentID), Kind: "comment",
		}); err != nil {
			s.log.Error("create comment notification", "post", postID, "user", id, "err", err)
			return
		}
	}
}
