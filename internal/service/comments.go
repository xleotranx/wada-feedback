package service

import (
	"context"
	"database/sql"
	"fmt"
	"strconv"
	"time"

	mailer "wada-feedback/internal/mail"
	"wada-feedback/internal/store/db"
	"wada-feedback/internal/webhook"
)

const (
	maxCommentLen    = 2000
	commentsPageSize = 50
)

type Comment struct {
	ID          int64        `json:"id"`
	PostID      int64        `json:"postId"`
	Body        string       `json:"body"`
	Author      Author       `json:"author"`
	Attachments []Attachment `json:"attachments,omitempty"`
	CreatedAt   time.Time    `json:"createdAt"`
	EditedAt    *time.Time   `json:"editedAt,omitempty"`
}

// CommentEditWindow is how long after posting an author may fix a comment.
const CommentEditWindow = 15 * time.Minute

type CommentPage struct {
	Comments []Comment `json:"comments"`
	Next     string    `json:"next,omitempty"`
}

// ListComments returns the newest page of comments, ascending for display.
// Pass the previous page's Next as before to load earlier comments.
func (s *Service) ListComments(ctx context.Context, postID, before int64) (*CommentPage, error) {
	if _, err := s.store.GetPostMeta(ctx, postID); err != nil {
		if isNoRows(err) {
			return nil, ErrPostNotFound
		}
		return nil, err
	}
	rows, err := s.store.ListComments(ctx, db.ListCommentsParams{
		PostID: postID, Before: before, Lim: commentsPageSize + 1,
	})
	if err != nil {
		return nil, err
	}
	page := &CommentPage{Comments: []Comment{}}
	if len(rows) > commentsPageSize {
		rows = rows[:commentsPageSize]
		page.Next = strconv.FormatInt(rows[len(rows)-1].ID, 10)
	}
	byComment := make(map[int64][]Attachment)
	edited := map[int64]int64{}
	if len(rows) > 0 {
		if edited, err = s.store.CommentsEditedAt(ctx, postID, rows[len(rows)-1].ID, rows[0].ID); err != nil {
			return nil, err
		}
		attRows, err := s.store.ListCommentAttachmentsBetween(ctx, db.ListCommentAttachmentsBetweenParams{
			PostID: postID, MinID: rows[len(rows)-1].ID, MaxID: rows[0].ID,
		})
		if err != nil {
			return nil, err
		}
		for _, a := range attRows {
			if a.CommentID.Valid {
				byComment[a.CommentID.Int64] = append(byComment[a.CommentID.Int64], toAttachment(a))
			}
		}
	}
	// The query pages newest first; the UI reads chronologically.
	page.Comments = make([]Comment, len(rows))
	for i, r := range rows {
		page.Comments[len(rows)-1-i] = Comment{
			ID: r.ID, PostID: r.PostID, Body: r.Body, CreatedAt: unix(r.CreatedAt),
			Author:      Author{ID: r.AuthorID, Name: displayName(r.AuthorName), IsAdmin: r.AuthorRole == "admin"},
			Attachments: byComment[r.ID],
		}
		if at, ok := edited[r.ID]; ok {
			t := unix(at)
			page.Comments[len(rows)-1-i].EditedAt = &t
		}
	}
	return page, nil
}

func (s *Service) CreateComment(ctx context.Context, u *User, postID int64, body string, attachmentIDs []int64) (*Comment, error) {
	if u == nil {
		return nil, ErrUnauthorized
	}
	body = cleanText(body)
	if n := runeLen(body); n < 1 || n > maxCommentLen {
		return nil, invalid("invalid_comment", fmt.Sprintf("Comments need between 1 and %d characters.", maxCommentLen))
	}
	attachmentIDs = dedupeIDs(attachmentIDs)
	if len(attachmentIDs) > maxCommentAttachments {
		return nil, invalid("too_many_images", fmt.Sprintf("You can attach up to %d images per comment.", maxCommentAttachments))
	}
	var (
		c    db.Comment
		meta db.GetPostMetaRow
		atts []Attachment
	)
	err := s.store.Tx(ctx, func(q *db.Queries) error {
		var err error
		meta, err = q.GetPostMeta(ctx, postID)
		if isNoRows(err) {
			return ErrPostNotFound
		}
		if err != nil {
			return err
		}
		if meta.MergedIntoID.Valid && !u.Admin() {
			return ErrPostMerged
		}
		if StatusKind(meta.Status).Closed() && !u.Admin() {
			return ErrPostClosed
		}
		if c, err = q.CreateComment(ctx, db.CreateCommentParams{PostID: postID, AuthorID: u.ID, Body: body}); err != nil {
			return err
		}
		for _, aid := range attachmentIDs {
			n, err := q.AttachToComment(ctx, db.AttachToCommentParams{
				CommentID:  sql.NullInt64{Int64: c.ID, Valid: true},
				ID:         aid,
				UploaderID: u.ID,
			})
			if err != nil {
				return err
			}
			if n == 0 {
				return invalid("invalid_attachment", "One of the uploaded images is no longer available.")
			}
			row, err := q.GetAttachment(ctx, aid)
			if err != nil {
				return err
			}
			atts = append(atts, toAttachment(row))
		}
		return q.AddCommentCount(ctx, db.AddCommentCountParams{Delta: 1, ID: postID})
	})
	if err != nil {
		return nil, err
	}
	comment := &Comment{
		ID: c.ID, PostID: c.PostID, Body: c.Body, CreatedAt: unix(c.CreatedAt),
		Author:      Author{ID: u.ID, Name: displayName(u.Name), IsAdmin: u.IsAdmin},
		Attachments: atts,
	}
	sideCtx, cancel := detach(ctx)
	defer cancel()
	s.createCommentNotifications(sideCtx, u, meta.ID, comment.ID)
	s.notifyNewComment(sideCtx, u, meta, comment)
	return comment, nil
}

func (s *Service) notifyNewComment(ctx context.Context, commenter *User, meta db.GetPostMetaRow, c *Comment) {
	postURL := fmt.Sprintf("%s/p/%d-%s", s.opts.BaseURL, meta.ID, Slug(meta.Title))
	site := s.SiteNameCtx(ctx)
	sent := map[int64]bool{commenter.ID: true}
	sendTo := func(userID int64, email, userLang string) {
		if sent[userID] {
			return
		}
		sent[userID] = true
		unsub := s.UnsubscribeURL(userID)
		subject, body := newCommentEmail(parseLang(userLang), site, c.Author.Name, commenter.Admin(), meta.Title, c.Body, postURL, unsub)
		_ = s.mail.Send(ctx, mailer.Message{To: email, Subject: subject, Body: body})
	}

	if commenter.Admin() {
		subs, err := s.store.ListCommentSubscribers(ctx, meta.ID)
		if err != nil {
			s.log.Error("list comment subscribers", "post", meta.ID, "err", err)
		} else {
			for _, sub := range subs {
				sendTo(sub.ID, sub.Email, sub.Lang)
			}
		}
	} else {
		if author, err := s.store.GetUserByID(ctx, meta.AuthorID); err == nil && author.NotifyStatus != 0 {
			sendTo(author.ID, author.Email, author.Lang)
		}
		if s.notifyAdminsEnabled(ctx) {
			if admins, err := s.store.ListAdmins(ctx); err == nil {
				for _, a := range admins {
					if a.NotifyStatus != 0 {
						sendTo(a.ID, a.Email, a.Lang)
					}
				}
			}
		}
	}

	s.emitWebhook(ctx, "comment.created", postURL,
		fmt.Sprintf("[%s] New comment from %s on \"%s\"", site, c.Author.Name, meta.Title),
		&webhook.PostPayload{
			ID:     meta.ID,
			Title:  meta.Title,
			Status: meta.Status,
		},
		&webhook.CommentPayload{
			ID:     c.ID,
			Body:   c.Body,
			Author: c.Author.Name,
		})
}

// DeleteComment lets authors remove their own comments and admins remove any.
// EditComment lets the author fix their own comment within CommentEditWindow
// of posting. It sends no new notifications.
func (s *Service) EditComment(ctx context.Context, u *User, id int64, body string) (*Comment, error) {
	if u == nil {
		return nil, ErrUnauthorized
	}
	body = cleanText(body)
	if n := runeLen(body); n < 1 || n > maxCommentLen {
		return nil, invalid("invalid_comment", fmt.Sprintf("Comments need between 1 and %d characters.", maxCommentLen))
	}
	c, err := s.store.GetComment(ctx, id)
	if isNoRows(err) {
		return nil, ErrCommentGone
	}
	if err != nil {
		return nil, err
	}
	if c.AuthorID != u.ID {
		return nil, ErrForbidden
	}
	now := s.Now()
	if now.Sub(unix(c.CreatedAt)) > CommentEditWindow {
		return nil, ErrCommentEditClosed
	}
	meta, err := s.store.GetPostMeta(ctx, c.PostID)
	if err != nil {
		return nil, err
	}
	if (meta.MergedIntoID.Valid || StatusKind(meta.Status).Closed()) && !u.Admin() {
		return nil, ErrPostClosed
	}
	if err := s.store.EditComment(ctx, id, body, now.Unix()); err != nil {
		return nil, err
	}
	page, err := s.ListComments(ctx, c.PostID, id+1)
	if err != nil {
		return nil, err
	}
	for _, pc := range page.Comments {
		if pc.ID == id {
			return &pc, nil
		}
	}
	return nil, ErrCommentGone
}

func (s *Service) DeleteComment(ctx context.Context, u *User, id int64) error {
	if u == nil {
		return ErrUnauthorized
	}
	var files []string
	err := s.store.Tx(ctx, func(q *db.Queries) error {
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
		files, err = q.ListAttachmentFilenamesByComment(ctx, sql.NullInt64{Int64: id, Valid: true})
		if err != nil {
			return err
		}
		if err := q.DeleteCommentNotifications(ctx, sql.NullInt64{Int64: id, Valid: true}); err != nil {
			return err
		}
		if err := q.DeleteComment(ctx, id); err != nil {
			return err
		}
		return q.AddCommentCount(ctx, db.AddCommentCountParams{Delta: -1, ID: c.PostID})
	})
	if err != nil {
		return err
	}
	s.removeFiles(files)
	return nil
}
