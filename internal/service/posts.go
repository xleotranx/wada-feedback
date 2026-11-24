package service

import (
	"context"
	"database/sql"
	"fmt"
	"strconv"
	"strings"
	"time"

	mailer "wada-feedback/internal/mail"
	"wada-feedback/internal/store"
	"wada-feedback/internal/store/db"
)

const (
	pageSize        = 20
	minTitleLen     = 5
	maxTitleLen     = 120
	maxBodyLen      = 5000
	maxPostsPerHour = 10
	roadmapLimit    = 50
	activityLimit   = 50
)

type Post struct {
	ID         int64     `json:"id"`
	Slug       string    `json:"slug"`
	Title      string    `json:"title"`
	Body       string    `json:"body,omitempty"`
	Status     Status    `json:"status"`
	Response   string    `json:"response,omitempty"`
	ResponseBy string    `json:"responseBy,omitempty"`
	Votes      int64     `json:"votes"`
	Comments   int64     `json:"comments"`
	Voted      bool      `json:"voted"`
	Author     Author    `json:"author"`
	CreatedAt  time.Time `json:"createdAt"`
	UpdatedAt  time.Time `json:"updatedAt,omitzero"`
}

type PostPage struct {
	Posts      []Post `json:"posts"`
	NextCursor string `json:"nextCursor,omitempty"`
}

type ListInput struct {
	Sort   string // top | new
	Status string // "" = all
	Query  string
	Cursor string
}

func viewerID(u *User) int64 {
	if u == nil {
		return 0
	}
	return u.ID
}

func nullInt(v int64) sql.NullInt64 { return sql.NullInt64{Int64: v, Valid: true} }

func fromSummary(p store.PostSummary) Post {
	return Post{
		ID: p.ID, Slug: Slug(p.Title), Title: p.Title, Status: Status(p.Status),
		Votes: p.VoteCount, Comments: p.CommentCount, Voted: p.Voted,
		Author:    Author{Name: displayName(p.AuthorName)},
		CreatedAt: unix(p.CreatedAt),
	}
}

func fromSummaries(ps []store.PostSummary) []Post {
	out := make([]Post, len(ps))
	for i, p := range ps {
		out[i] = fromSummary(p)
	}
	return out
}

func (s *Service) ListPosts(ctx context.Context, viewer *User, in ListInput) (*PostPage, error) {
	p := store.ListParams{Sort: "top", Query: in.Query, Limit: pageSize + 1, ViewerID: viewerID(viewer)}
	if in.Sort == "new" {
		p.Sort = "new"
	}
	if in.Status != "" {
		if !Status(in.Status).Valid() {
			return nil, invalid("invalid_status", "Unknown status.")
		}
		p.Statuses = []string{in.Status}
	}
	if in.Cursor != "" {
		if p.Sort == "new" {
			n, err := strconv.ParseInt(in.Cursor, 10, 64)
			if err != nil || n < 0 {
				return nil, invalid("invalid_cursor", "Invalid page cursor.")
			}
			p.AfterID = n
		} else {
			votes, id, ok := strings.Cut(in.Cursor, ":")
			v, verr := strconv.ParseInt(votes, 10, 64)
			top, ierr := strconv.ParseInt(id, 10, 64)
			if !ok || verr != nil || ierr != nil || v < 0 || top < 0 {
				return nil, invalid("invalid_cursor", "Invalid page cursor.")
			}
			p.AfterVotes, p.AfterID = v, top
		}
	}
	rows, err := s.store.ListPosts(ctx, p)
	if err != nil {
		return nil, err
	}
	page := &PostPage{}
	if len(rows) > pageSize {
		rows = rows[:pageSize]
		last := rows[len(rows)-1]
		if p.Sort == "new" {
			page.NextCursor = strconv.FormatInt(last.ID, 10)
		} else {
			page.NextCursor = fmt.Sprintf("%d:%d", last.VoteCount, last.ID)
		}
	}
	page.Posts = fromSummaries(rows)
	return page, nil
}

func (s *Service) SimilarPosts(ctx context.Context, viewer *User, q string) ([]Post, error) {
	if runeLen(q) > maxTitleLen*2 {
		q = string([]rune(q)[:maxTitleLen*2])
	}
	rows, err := s.store.SimilarPosts(ctx, q, 5, viewerID(viewer))
	if err != nil {
		return nil, err
	}
	return fromSummaries(rows), nil
}

func (s *Service) GetPost(ctx context.Context, viewer *User, id int64) (*Post, error) {
	r, err := s.store.GetPost(ctx, db.GetPostParams{ViewerID: viewerID(viewer), ID: id})
	if isNoRows(err) {
		return nil, ErrPostNotFound
	}
	if err != nil {
		return nil, err
	}
	p := &Post{
		ID: r.ID, Slug: Slug(r.Title), Title: r.Title, Body: r.Body, Status: Status(r.Status),
		Response: r.Response, Votes: r.VoteCount, Comments: r.CommentCount, Voted: r.Voted,
		Author:    Author{ID: r.AuthorID, Name: displayName(r.AuthorName)},
		CreatedAt: unix(r.CreatedAt),
	}
	if r.Response != "" {
		p.ResponseBy = r.ResponseByName
	}
	if r.UpdatedAt != r.CreatedAt {
		p.UpdatedAt = unix(r.UpdatedAt)
	}
	return p, nil
}

func validatePost(title, body string) (string, string, error) {
	title, body = cleanLine(title), cleanText(body)
	if n := runeLen(title); n < minTitleLen || n > maxTitleLen {
		return "", "", invalid("invalid_title",
			fmt.Sprintf("Please give your idea a title between %d and %d characters.", minTitleLen, maxTitleLen))
	}
	if runeLen(body) > maxBodyLen {
		return "", "", invalid("invalid_body", fmt.Sprintf("Please keep the description under %d characters.", maxBodyLen))
	}
	return title, body, nil
}

func (s *Service) CreatePost(ctx context.Context, u *User, title, body string) (*Post, error) {
	title, body, err := validatePost(title, body)
	if err != nil {
		return nil, err
	}
	if !u.Admin() {
		n, err := s.store.CountPostsByAuthorSince(ctx, db.CountPostsByAuthorSinceParams{
			AuthorID: u.ID, Since: s.Now().Add(-time.Hour).Unix(),
		})
		if err != nil {
			return nil, err
		}
		if n >= maxPostsPerHour {
			return nil, ErrTooManyPosts
		}
	}
	var id int64
	err = s.store.Tx(ctx, func(q *db.Queries) error {
		var err error
		if id, err = q.CreatePost(ctx, db.CreatePostParams{AuthorID: u.ID, Title: title, Body: body}); err != nil {
			return err
		}
		// Authors automatically support their own idea.
		if _, err = q.InsertVote(ctx, db.InsertVoteParams{PostID: id, UserID: u.ID}); err != nil {
			return err
		}
		_, err = q.AddVoteCount(ctx, db.AddVoteCountParams{Delta: 1, ID: id})
		return err
	})
	if err != nil {
		return nil, err
	}
	return s.GetPost(ctx, u, id)
}

// editablePost loads a post and checks the author-while-open rule.
func (s *Service) editablePost(ctx context.Context, u *User, id int64, allowAdmin bool) (db.GetPostMetaRow, error) {
	meta, err := s.store.GetPostMeta(ctx, id)
	if isNoRows(err) {
		return meta, ErrPostNotFound
	}
	if err != nil {
		return meta, err
	}
	if allowAdmin && u.Admin() {
		return meta, nil
	}
	if meta.AuthorID != u.ID || Status(meta.Status) != StatusOpen {
		return meta, ErrNotEditable
	}
	return meta, nil
}

func (s *Service) UpdatePost(ctx context.Context, u *User, id int64, title, body string) (*Post, error) {
	title, body, err := validatePost(title, body)
	if err != nil {
		return nil, err
	}
	if _, err := s.editablePost(ctx, u, id, false); err != nil {
		return nil, err
	}
	if err := s.store.UpdatePost(ctx, db.UpdatePostParams{Title: title, Body: body, ID: id}); err != nil {
		return nil, err
	}
	return s.GetPost(ctx, u, id)
}

func (s *Service) DeletePost(ctx context.Context, u *User, id int64) error {
	if _, err := s.editablePost(ctx, u, id, true); err != nil {
		return err
	}
	return s.store.DeletePost(ctx, id)
}

// SetStatus changes a post's status and official response (admins only) and
// emails the author and voters when the status actually changes.
func (s *Service) SetStatus(ctx context.Context, admin *User, id int64, status Status, response string) (*Post, error) {
	if !admin.Admin() {
		return nil, ErrForbidden
	}
	if !status.Valid() {
		return nil, invalid("invalid_status", "Unknown status.")
	}
	response = cleanText(response)
	if runeLen(response) > maxBodyLen {
		return nil, invalid("invalid_response", fmt.Sprintf("Please keep the response under %d characters.", maxBodyLen))
	}
	meta, err := s.store.GetPostMeta(ctx, id)
	if isNoRows(err) {
		return nil, ErrPostNotFound
	}
	if err != nil {
		return nil, err
	}
	responseBy := sql.NullInt64{}
	if response != "" {
		responseBy = nullInt(admin.ID)
	}
	if err := s.store.SetPostStatus(ctx, db.SetPostStatusParams{
		Status: string(status), Response: response, ResponseBy: responseBy, ID: id,
	}); err != nil {
		return nil, err
	}
	if Status(meta.Status) != status {
		s.notifyStatusChange(ctx, admin, id, meta.Title, status, response)
	}
	return s.GetPost(ctx, admin, id)
}

func (s *Service) notifyStatusChange(ctx context.Context, admin *User, id int64, title string, status Status, response string) {
	emails, err := s.store.ListSubscribers(ctx, id)
	if err != nil {
		s.log.Error("list subscribers", "post", id, "err", err)
		return
	}
	link := fmt.Sprintf("%s/p/%d-%s", s.opts.BaseURL, id, Slug(title))
	for _, sub := range emails {
		if sub.Email == admin.Email {
			continue
		}
		body := fmt.Sprintf("Good news: there's an update on an idea you care about.\n\n"+
			"\"%s\" is now: %s\n", title, status.Label())
		if response != "" {
			body += fmt.Sprintf("\nThe %s team says:\n\n%s\n", s.opts.SiteName, response)
		}
		body += fmt.Sprintf("\nSee the idea: %s\n", link)
		body += fmt.Sprintf("\nDon't want these emails? Unsubscribe: %s/api/unsubscribe?u=%d&token=%s\n",
			s.opts.BaseURL, sub.ID, s.UnsubscribeToken(sub.ID))
		_ = s.mail.Send(ctx, mailer.Message{
			To:      sub.Email,
			Subject: fmt.Sprintf("Update: \"%s\" is now %s", title, status.Label()),
			Body:    body,
		})
	}
}

type Roadmap struct {
	Planned    []Post `json:"planned"`
	InProgress []Post `json:"inProgress"`
	Done       []Post `json:"done"`
}

func (s *Service) Roadmap(ctx context.Context, viewer *User) (*Roadmap, error) {
	list := func(st Status) ([]Post, error) {
		rows, err := s.store.ListPosts(ctx, store.ListParams{
			Statuses: []string{string(st)}, Limit: roadmapLimit, ViewerID: viewerID(viewer),
		})
		return fromSummaries(rows), err
	}
	var (
		r   Roadmap
		err error
	)
	if r.Planned, err = list(StatusPlanned); err != nil {
		return nil, err
	}
	if r.InProgress, err = list(StatusInProgress); err != nil {
		return nil, err
	}
	if r.Done, err = list(StatusDone); err != nil {
		return nil, err
	}
	return &r, nil
}

type Activity struct {
	Submitted []Post `json:"submitted"`
	Voted     []Post `json:"voted"`
}

func (s *Service) UserActivity(ctx context.Context, u *User) (*Activity, error) {
	submitted, err := s.store.ListSubmittedPosts(ctx, u.ID, activityLimit)
	if err != nil {
		return nil, err
	}
	voted, err := s.store.ListVotedPosts(ctx, u.ID, activityLimit)
	if err != nil {
		return nil, err
	}
	return &Activity{
		Submitted: fromSummaries(submitted),
		Voted:     fromSummaries(voted),
	}, nil
}
