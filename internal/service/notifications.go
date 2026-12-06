package service

import (
	"context"
	"strconv"
	"time"

	"wada-feedback/internal/store/db"
)

type FollowResult struct {
	Following bool `json:"following"`
}

type Notification struct {
	ID            int64      `json:"id"`
	Kind          string     `json:"kind"` // status | comment
	Status        Status     `json:"status,omitempty"`
	StatusName    string     `json:"statusName,omitempty"`
	StatusKind    StatusKind `json:"statusKind,omitempty"`
	PostID        int64      `json:"postId"`
	PostSlug      string     `json:"postSlug"`
	PostTitle     string     `json:"postTitle"`
	CommentID     int64      `json:"commentId,omitempty"`
	CommentBody   string     `json:"commentBody,omitempty"`
	CommentAuthor string     `json:"commentAuthor,omitempty"`
	Read          bool       `json:"read"`
	CreatedAt     time.Time  `json:"createdAt"`
}

type NotificationPage struct {
	Notifications []Notification `json:"notifications"`
	Unread        int64          `json:"unread"`
	Next          string         `json:"next,omitempty"`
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

const notificationsPageSize = 50

func (s *Service) Notifications(ctx context.Context, u *User, before int64) (*NotificationPage, error) {
	rows, err := s.store.ListNotifications(ctx, db.ListNotificationsParams{
		UserID: u.ID, Before: before, Lim: notificationsPageSize + 1,
	})
	if err != nil {
		return nil, err
	}
	page := &NotificationPage{}
	if len(rows) > notificationsPageSize {
		rows = rows[:notificationsPageSize]
		page.Next = strconv.FormatInt(rows[len(rows)-1].ID, 10)
	}
	unread, err := s.store.CountUnreadNotifications(ctx, u.ID)
	if err != nil {
		return nil, err
	}
	out := make([]Notification, 0, len(rows))
	for _, r := range rows {
		n := Notification{
			ID: r.ID, Kind: r.Kind, Status: Status(r.Status),
			StatusName: r.StatusName, StatusKind: StatusKind(r.StatusKind),
			PostID: r.PostID, PostSlug: Slug(r.PostTitle), PostTitle: r.PostTitle,
			CommentBody: r.CommentBody, CommentAuthor: r.CommentAuthor,
			Read: r.ReadAt.Valid, CreatedAt: unix(r.CreatedAt),
		}
		if r.CommentID.Valid {
			n.CommentID = r.CommentID.Int64
		}
		out = append(out, n)
	}
	page.Notifications, page.Unread = out, unread
	return page, nil
}

func (s *Service) MarkNotificationsRead(ctx context.Context, u *User) error {
	return s.store.MarkNotificationsRead(ctx, u.ID)
}

// createStatusNotifications mirrors the status-email audience in the in-app inbox.
func (s *Service) createStatusNotifications(ctx context.Context, actor *User, postID int64, status db.Status) {
	s.createPostNotifications(ctx, actor, postID, "status", status.Slug)
}

// createResponseNotifications tells the same audience about a new official
// response without pretending the status moved. The notifications table only
// allows status/comment kinds, so an empty status marks a response-only update.
// shortcut: add a "response" kind if the inbox grows a filter for it.
func (s *Service) createResponseNotifications(ctx context.Context, actor *User, postID int64) {
	s.createPostNotifications(ctx, actor, postID, "status", "")
}

func (s *Service) createPostNotifications(ctx context.Context, actor *User, postID int64, kind, status string) {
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
			UserID: id, PostID: postID, Kind: kind, Status: status,
		}); err != nil {
			s.log.Error("create status notification", "post", postID, "user", id, "err", err)
			continue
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
			continue
		}
	}
}
