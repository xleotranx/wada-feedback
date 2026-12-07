package service

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"sync"
	"time"

	mailer "wada-feedback/internal/mail"
	"wada-feedback/internal/store"
	"wada-feedback/internal/store/db"
	"wada-feedback/internal/webhook"
)

const (
	pageSize         = 20
	trendingWindow   = 14 * 24 * time.Hour // "trending" counts votes from the last two weeks
	minTitleLen      = 5
	maxTitleLen      = 120
	maxBodyLen       = 5000
	maxPostsPerHour  = 10
	roadmapLimit     = 50
	roadmapDoneLimit = 8 // the changelog column stays short; the board holds the rest
	activityLimit    = 50
)

type PostRef struct {
	ID    int64  `json:"id"`
	Slug  string `json:"slug"`
	Title string `json:"title"`
}

type Post struct {
	ID          int64        `json:"id"`
	Slug        string       `json:"slug"`
	Title       string       `json:"title"`
	Body        string       `json:"body,omitempty"`
	Status      Status       `json:"status"`
	StatusName  string       `json:"statusName,omitempty"`
	StatusKind  StatusKind   `json:"statusKind"`
	Category    *Category    `json:"category,omitempty"`
	MergedInto  *PostRef     `json:"mergedInto,omitempty"`
	Response    string       `json:"response,omitempty"`
	ResponseBy  string       `json:"responseBy,omitempty"`
	Votes       int64        `json:"votes"`
	Comments    int64        `json:"comments"`
	Voted       bool         `json:"voted"`
	Following   bool         `json:"following"`
	Author      Author       `json:"author"`
	Attachments []Attachment `json:"attachments,omitempty"`
	CreatedAt   time.Time    `json:"createdAt"`
	UpdatedAt   time.Time    `json:"updatedAt,omitzero"`
	// Set when an admin publishes this shipped idea on the public changelog.
	ChangelogPublishedAt *time.Time `json:"changelogPublishedAt,omitempty"`
}

type CreatePostInput struct {
	Title           string
	Body            string
	CategoryID      *int64
	AttachmentIDs   []int64
	OnBehalfOfEmail string
	OnBehalfOfName  string
}

type UpdatePostInput struct {
	Title         string
	Body          string
	CategoryID    *int64
	CategorySet   bool
	AttachmentIDs *[]int64
}

type PostPage struct {
	Posts      []Post `json:"posts"`
	NextCursor string `json:"nextCursor,omitempty"`
}

type ListInput struct {
	Sort       string // top | new | trending
	Mine       bool   // only ideas the viewer wrote or voted for
	Status     string // named status slug, "" = all
	StatusKind string // behavior stage (planned, done…), "" = all
	Category   string // slug, "" = all
	Query      string
	Cursor     string
}

func viewerID(u *User) int64 {
	if u == nil {
		return 0
	}
	return u.ID
}

func nullInt(v int64) sql.NullInt64 { return sql.NullInt64{Int64: v, Valid: true} }

func nullString(v string) sql.NullString { return sql.NullString{String: v, Valid: true} }

func fromSummary(p store.PostSummary) Post {
	var cat *Category
	if p.CategoryID.Valid && p.CategorySlug != "" {
		cat = &Category{ID: p.CategoryID.Int64, Slug: p.CategorySlug, Name: p.CategoryName}
	}
	return Post{
		ID: p.ID, Slug: Slug(p.Title), Title: p.Title, Status: Status(p.StatusKey),
		StatusName: p.StatusName, StatusKind: StatusKind(p.StatusKind),
		Category: cat,
		Votes:    p.VoteCount, Comments: p.CommentCount, Voted: p.Voted,
		Author:    Author{Name: displayName(p.AuthorName)},
		CreatedAt: unix(p.CreatedAt),
		UpdatedAt: unix(p.UpdatedAt),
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
	p := store.ListParams{Sort: "top", CategorySlug: strings.TrimSpace(in.Category), Query: in.Query, Limit: pageSize + 1, ViewerID: viewerID(viewer)}
	switch in.Sort {
	case "new", "trending":
		p.Sort = in.Sort
	}
	if p.Sort == "trending" {
		p.TrendingSince = s.Now().Add(-trendingWindow).Unix()
	}
	if in.Mine {
		if viewer == nil {
			return &PostPage{Posts: []Post{}}, nil // nothing is "mine" before signing in
		}
		p.Mine = true
	}
	if in.Status != "" {
		if _, err := s.store.GetStatus(ctx, in.Status); isNoRows(err) {
			return nil, invalid("invalid_status", "Unknown status.")
		} else if err != nil {
			return nil, err
		}
		p.StatusKeys = []string{in.Status}
	}
	if in.StatusKind != "" {
		kind := StatusKind(in.StatusKind)
		if !kind.Valid() {
			return nil, invalid("invalid_status", "Unknown status.")
		}
		p.StatusKinds = []string{string(kind)}
	}
	var seen []int64
	legacyTop := false
	if in.Cursor != "" {
		ids, isSeenCursor, err := decodeSeenCursor(in.Cursor)
		if isSeenCursor {
			// Seen-id cursors only make sense for the top sort; letting one
			// through for new would ignore ExcludeIDs and repeat page one.
			if err != nil || p.Sort == "new" {
				return nil, invalid("invalid_cursor", "Invalid page cursor.")
			}
			seen = ids
			p.ExcludeIDs = ids
		} else if p.Sort == "new" {
			created, id, ok := strings.Cut(in.Cursor, ":")
			c, cerr := strconv.ParseInt(created, 10, 64)
			n, ierr := strconv.ParseInt(id, 10, 64)
			if !ok || cerr != nil || ierr != nil || c < 0 || n <= 0 {
				return nil, invalid("invalid_cursor", "Invalid page cursor.")
			}
			p.AfterCreatedAt, p.AfterID = c, n
		} else if p.Sort == "trending" {
			return nil, invalid("invalid_cursor", "Invalid page cursor.")
		} else {
			// Cursor from before the seen-id format.
			votes, id, ok := strings.Cut(in.Cursor, ":")
			v, verr := strconv.ParseInt(votes, 10, 64)
			top, ierr := strconv.ParseInt(id, 10, 64)
			if !ok || verr != nil || ierr != nil || v < 0 || top <= 0 {
				return nil, invalid("invalid_cursor", "Invalid page cursor.")
			}
			p.AfterVotes, p.AfterID = v, top
			legacyTop = true
		}
	}
	rows, err := s.store.ListPosts(ctx, p)
	if err != nil {
		return nil, err
	}
	page := &PostPage{}
	if len(rows) > pageSize {
		rows = rows[:pageSize]
		if p.Sort == "new" {
			last := rows[len(rows)-1]
			page.NextCursor = fmt.Sprintf("%d:%d", last.CreatedAt, last.ID)
		} else if legacyTop {
			// Stay on the old keyset cursor for this client. Switching to the
			// seen-id format here would forget the pages before the cursor and
			// let page one reappear on the following request.
			last := rows[len(rows)-1]
			page.NextCursor = fmt.Sprintf("%d:%d", last.VoteCount, last.ID)
		} else {
			// The next page is the current top among posts not yet shown, so
			// vote changes cannot repeat a row or hide one behind the cursor.
			for _, row := range rows {
				seen = append(seen, row.ID)
			}
			next, err := encodeSeenCursor(seen)
			if errors.Is(err, errBadCursor) {
				// Too many pages for one stateless cursor; stop rather than
				// hand the client a token we cannot bind or read back.
				next = ""
			} else if err != nil {
				return nil, err
			}
			page.NextCursor = next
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
	atts, err := s.store.ListPostAttachments(ctx, nullInt(id))
	if err != nil {
		return nil, err
	}
	var cat *Category
	if r.CategoryID.Valid && r.CategorySlug != "" {
		cat = &Category{ID: r.CategoryID.Int64, Slug: r.CategorySlug, Name: r.CategoryName}
	}
	var mergedInto *PostRef
	if r.MergedIntoID.Valid && r.MergedIntoTitle != "" {
		mergedInto = &PostRef{ID: r.MergedIntoID.Int64, Slug: Slug(r.MergedIntoTitle), Title: r.MergedIntoTitle}
	}
	statusKey := r.Status
	if r.StatusKey.Valid {
		statusKey = r.StatusKey.String
	}
	p := &Post{
		ID: r.ID, Slug: Slug(r.Title), Title: r.Title, Body: r.Body,
		Status: Status(statusKey), StatusName: r.StatusName, StatusKind: StatusKind(r.Status),
		Category:   cat,
		MergedInto: mergedInto,
		Response:   r.Response, Votes: r.VoteCount, Comments: r.CommentCount, Voted: r.Voted, Following: r.IsFollowing,
		Author:      Author{ID: r.AuthorID, Name: displayName(r.AuthorName)},
		Attachments: toAttachments(atts),
		CreatedAt:   unix(r.CreatedAt),
	}
	if r.Response != "" {
		p.ResponseBy = r.ResponseByName
	}
	p.UpdatedAt = unix(r.UpdatedAt)
	if r.ChangelogPublishedAt.Valid {
		t := unix(r.ChangelogPublishedAt.Int64)
		p.ChangelogPublishedAt = &t
	}
	return p, nil
}

const changelogLimit = 50

type ChangelogPage struct {
	Posts   []Post `json:"posts"`
	HasMore bool   `json:"hasMore"`
}

// Changelog lists shipped ideas an admin chose to publish, newest first.
func (s *Service) Changelog(ctx context.Context) (*ChangelogPage, error) {
	rows, err := s.store.ListChangelog(ctx, changelogLimit+1)
	if err != nil {
		return nil, err
	}
	hasMore := len(rows) > changelogLimit
	if hasMore {
		rows = rows[:changelogLimit]
	}
	out := make([]Post, 0, len(rows))
	for _, r := range rows {
		var cat *Category
		if r.CategoryID.Valid && r.CategorySlug != "" {
			cat = &Category{ID: r.CategoryID.Int64, Slug: r.CategorySlug, Name: r.CategoryName}
		}
		statusKey := r.Status
		if r.StatusKey.Valid {
			statusKey = r.StatusKey.String
		}
		p := Post{
			ID: r.ID, Slug: Slug(r.Title), Title: r.Title,
			Status: Status(statusKey), StatusName: r.StatusName, StatusKind: StatusKind(r.Status),
			Category: cat, Response: r.Response, Votes: r.VoteCount, Comments: r.CommentCount,
			Author:    Author{ID: r.AuthorID, Name: displayName(r.AuthorName)},
			CreatedAt: unix(r.CreatedAt),
		}
		if r.ChangelogPublishedAt.Valid {
			t := unix(r.ChangelogPublishedAt.Int64)
			p.ChangelogPublishedAt = &t
		}
		atts, err := s.store.ListPostAttachments(ctx, nullInt(r.ID))
		if err != nil {
			return nil, err
		}
		p.Attachments = toAttachments(atts)
		out = append(out, p)
	}
	return &ChangelogPage{Posts: out, HasMore: hasMore}, nil
}

// SetChangelogPublished publishes or hides a shipped idea on the public changelog.
func (s *Service) SetChangelogPublished(ctx context.Context, admin *User, id int64, published bool) (*Post, error) {
	if !admin.Admin() {
		return nil, ErrForbidden
	}
	err := s.store.Tx(ctx, func(q *db.Queries) error {
		meta, err := q.GetPostMeta(ctx, id)
		if isNoRows(err) {
			return ErrPostNotFound
		}
		if err != nil {
			return err
		}
		if published && meta.MergedIntoID.Valid {
			return ErrPostMerged
		}
		if published && StatusKind(meta.Status) != KindDone {
			return ErrPostNotDone
		}
		if published && cleanText(meta.Response) == "" {
			return invalid("empty_response", "Add an official response before publishing to the changelog.")
		}
		if published {
			return q.PublishPostChangelog(ctx, db.PublishPostChangelogParams{
				ChangelogPublishedAt: nullInt(s.Now().Unix()), ID: id,
			})
		}
		return q.UnpublishPostChangelog(ctx, id)
	})
	if err != nil {
		return nil, err
	}
	return s.GetPost(ctx, admin, id)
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

func (s *Service) resolveCategoryID(ctx context.Context, q *db.Queries, id *int64) (sql.NullInt64, error) {
	if id == nil || *id <= 0 {
		return sql.NullInt64{}, nil
	}
	if _, err := q.GetCategory(ctx, *id); isNoRows(err) {
		return sql.NullInt64{}, ErrCategoryNotFound
	} else if err != nil {
		return sql.NullInt64{}, err
	}
	return nullInt(*id), nil
}

func (s *Service) CreatePost(ctx context.Context, u *User, in CreatePostInput) (*Post, error) {
	if u == nil {
		return nil, ErrUnauthorized
	}
	title, body, err := validatePost(in.Title, in.Body)
	if err != nil {
		return nil, err
	}
	onBehalfEmail := strings.TrimSpace(in.OnBehalfOfEmail)
	onBehalfName := cleanLine(in.OnBehalfOfName)
	if onBehalfEmail != "" {
		if !u.Admin() {
			return nil, ErrForbidden
		}
		if onBehalfEmail, err = normalizeEmail(onBehalfEmail); err != nil {
			return nil, err
		}
		if runeLen(onBehalfName) > maxNameLen {
			return nil, invalid("invalid_name", fmt.Sprintf("Please keep your name under %d characters.", maxNameLen))
		}
	}
	var id int64
	err = s.store.Tx(ctx, func(q *db.Queries) error {
		// Count inside the write transaction so two concurrent requests cannot
		// both pass the check and exceed the hourly limit.
		if !u.Admin() {
			n, err := q.CountPostsByAuthorSince(ctx, db.CountPostsByAuthorSinceParams{
				AuthorID: u.ID, Since: s.Now().Add(-time.Hour).Unix(),
			})
			if err != nil {
				return err
			}
			if n >= maxPostsPerHour {
				return ErrTooManyPosts
			}
		}
		catID, err := s.resolveCategoryID(ctx, q, in.CategoryID)
		if err != nil {
			return err
		}
		authorID := u.ID
		if onBehalfEmail != "" {
			target, err := q.GetUserByEmail(ctx, onBehalfEmail)
			if isNoRows(err) {
				target, err = q.CreateUser(ctx, db.CreateUserParams{
					Email: onBehalfEmail,
					Role:  "member",
					Lang:  string(parseLang(u.Lang)),
				})
				if err != nil {
					return err
				}
				if onBehalfName != "" {
					if target, err = q.UpdateUserName(ctx, db.UpdateUserNameParams{Name: onBehalfName, ID: target.ID}); err != nil {
						return err
					}
				}
			} else if err != nil {
				return err
			} else if onBehalfName != "" && target.Name == "" {
				if target, err = q.UpdateUserName(ctx, db.UpdateUserNameParams{Name: onBehalfName, ID: target.ID}); err != nil {
					return err
				}
			}
			authorID = target.ID
		}
		status, err := q.GetDefaultStatus(ctx)
		if isNoRows(err) {
			return invalid("invalid_status", "No open status is configured.")
		}
		if err != nil {
			return err
		}
		if id, err = q.CreatePost(ctx, db.CreatePostParams{
			AuthorID: authorID, CategoryID: catID, Title: title, Body: body,
			Status: string(status.Kind), StatusKey: nullString(status.Slug),
		}); err != nil {
			return err
		}
		if err := attachIDsToPost(ctx, q, id, u.ID, in.AttachmentIDs); err != nil {
			return err
		}
		// Authors automatically support their own idea.
		if _, err = q.InsertVote(ctx, db.InsertVoteParams{PostID: id, UserID: authorID}); err != nil {
			return err
		}
		_, err = q.AddVoteCount(ctx, db.AddVoteCountParams{Delta: 1, ID: id})
		return err
	})
	if err != nil {
		return nil, err
	}
	post, err := s.GetPost(ctx, u, id)
	if err != nil {
		return nil, err
	}
	sideCtx, cancel := detach(ctx)
	defer cancel()
	s.sendAuthorReceipt(sideCtx, u, post, onBehalfEmail != "")
	s.notifyNewPost(sideCtx, u, post)
	return post, nil
}

// editablePost loads a post through q and checks the author-while-open rule.
// Callers pass the transaction's queries so the check and the write cannot be
// split by a concurrent close or merge.
func (s *Service) editablePost(ctx context.Context, q *db.Queries, u *User, id int64, allowAdmin bool) (db.GetPostMetaRow, error) {
	meta, err := q.GetPostMeta(ctx, id)
	if isNoRows(err) {
		return meta, ErrPostNotFound
	}
	if err != nil {
		return meta, err
	}
	if allowAdmin && u.Admin() {
		return meta, nil
	}
	if meta.MergedIntoID.Valid {
		return meta, ErrPostMerged
	}
	if meta.AuthorID != u.ID || StatusKind(meta.Status) != KindOpen {
		return meta, ErrNotEditable
	}
	return meta, nil
}

func (s *Service) UpdatePost(ctx context.Context, u *User, id int64, in UpdatePostInput) (*Post, error) {
	if u == nil {
		return nil, ErrUnauthorized
	}
	title, body, err := validatePost(in.Title, in.Body)
	if err != nil {
		return nil, err
	}
	var removedFiles []string
	err = s.store.Tx(ctx, func(q *db.Queries) error {
		// Admins may tidy any idea (typos, a clearer title, the right topic) at
		// any stage; members only their own open ones. Merged ideas stay frozen.
		meta, err := s.editablePost(ctx, q, u, id, true)
		if err != nil {
			return err
		}
		if meta.MergedIntoID.Valid {
			return ErrPostMerged
		}
		catID := meta.CategoryID
		if in.CategorySet {
			if catID, err = s.resolveCategoryID(ctx, q, in.CategoryID); err != nil {
				return err
			}
		}
		if err := q.UpdatePost(ctx, db.UpdatePostParams{Title: title, Body: body, CategoryID: catID, ID: id}); err != nil {
			return err
		}
		if in.AttachmentIDs == nil {
			return nil
		}
		wanted := dedupeIDs(*in.AttachmentIDs)
		if len(wanted) > maxPostAttachments {
			return invalid("too_many_images", fmt.Sprintf("You can attach up to %d images per idea.", maxPostAttachments))
		}
		existing, err := q.ListPostAttachments(ctx, nullInt(id))
		if err != nil {
			return err
		}
		keep := make(map[int64]bool, len(wanted))
		for _, wid := range wanted {
			keep[wid] = true
		}
		existingSet := make(map[int64]bool, len(existing))
		for _, ex := range existing {
			existingSet[ex.ID] = true
			if !keep[ex.ID] {
				if _, err := q.DeletePostAttachment(ctx, db.DeletePostAttachmentParams{ID: ex.ID, PostID: nullInt(id)}); err != nil {
					return err
				}
				removedFiles = append(removedFiles, ex.Filename)
			}
		}
		var newIDs []int64
		for _, wid := range wanted {
			if !existingSet[wid] {
				newIDs = append(newIDs, wid)
			}
		}
		return attachIDsToPost(ctx, q, id, u.ID, newIDs)
	})
	if err != nil {
		return nil, err
	}
	s.removeFiles(removedFiles)
	return s.GetPost(ctx, u, id)
}

func (s *Service) DeletePost(ctx context.Context, u *User, id int64) error {
	if u == nil {
		return ErrUnauthorized
	}
	var files []string
	err := s.store.Tx(ctx, func(q *db.Queries) error {
		if _, err := s.editablePost(ctx, q, u, id, true); err != nil {
			return err
		}
		sources, err := q.ListMergedSourceIDs(ctx, nullInt(id))
		if err != nil {
			return err
		}
		if len(sources) > 0 && !u.Admin() {
			return ErrPostHasMerged
		}
		ids := append([]int64{id}, sources...)
		for _, pid := range ids {
			got, err := q.ListAttachmentFilenamesByPost(ctx, db.ListAttachmentFilenamesByPostParams{
				PostID:   nullInt(pid),
				PostID_2: pid,
			})
			if err != nil {
				return err
			}
			files = append(files, got...)
		}
		// Merged sources are duplicates of this post and would otherwise be
		// released by ON DELETE SET NULL, so remove them with their target.
		for _, sid := range sources {
			if err := q.DeletePost(ctx, sid); err != nil {
				return err
			}
		}
		return q.DeletePost(ctx, id)
	})
	if err != nil {
		return err
	}
	s.removeFiles(files)
	return nil
}

// StatusUpdate is one admin save: status, official response, optional topic,
// and an optional changelog choice. Keeping them together makes the write
// atomic and lets a no-op save leave updated_at and the queue untouched.
type StatusUpdate struct {
	Status            Status
	Response          string
	CategoryID        *int64
	CategorySet       bool
	PublishChangelog  *bool
	ExpectedUpdatedAt int64 // 0 = no conflict check
}

// SetStatus changes a post's status and official response (admins only) and
// notifies the author and voters when either actually changes.
func (s *Service) SetStatus(ctx context.Context, admin *User, id int64, status Status, response string) (*Post, NotifyReport, error) {
	return s.UpdateStatus(ctx, admin, id, StatusUpdate{Status: status, Response: response})
}

// SetStatusWithPublish is SetStatus with an explicit changelog choice. The
// triage composer publishes in the same action as the status change; nil keeps
// the stored changelog state.
func (s *Service) SetStatusWithPublish(ctx context.Context, admin *User, id int64, status Status, response string, publish *bool) (*Post, NotifyReport, error) {
	return s.UpdateStatus(ctx, admin, id, StatusUpdate{Status: status, Response: response, PublishChangelog: publish})
}

func (s *Service) UpdateStatus(ctx context.Context, admin *User, id int64, in StatusUpdate) (*Post, NotifyReport, error) {
	if !admin.Admin() {
		return nil, NotifyReport{}, ErrForbidden
	}
	response := cleanText(in.Response)
	if runeLen(response) > maxBodyLen {
		return nil, NotifyReport{}, invalid("invalid_response", fmt.Sprintf("Please keep the response under %d characters.", maxBodyLen))
	}

	var (
		meta            db.GetPostMetaRow
		status          db.Status
		statusChanged   bool
		responseChanged bool
	)
	if err := s.store.Tx(ctx, func(q *db.Queries) error {
		var err error
		meta, err = q.GetPostMeta(ctx, id)
		if isNoRows(err) {
			return ErrPostNotFound
		}
		if err != nil {
			return err
		}
		if meta.MergedIntoID.Valid {
			return ErrPostMerged
		}
		if in.ExpectedUpdatedAt != 0 && meta.UpdatedAt != in.ExpectedUpdatedAt {
			return ErrPostChanged
		}
		status, err = q.GetStatus(ctx, string(in.Status))
		if isNoRows(err) {
			return invalid("invalid_status", "Unknown status.")
		}
		if err != nil {
			return err
		}
		kind := StatusKind(status.Kind)
		if in.PublishChangelog != nil && *in.PublishChangelog && kind != KindDone {
			return ErrPostNotDone
		}
		if kind == KindDone && response == "" &&
			(meta.ChangelogPublishedAt.Valid || (in.PublishChangelog != nil && *in.PublishChangelog)) {
			return invalid("empty_response", "Add an official response before publishing to the changelog.")
		}
		currentKey := meta.Status
		if meta.StatusKey.Valid {
			currentKey = meta.StatusKey.String
		}
		statusChanged = currentKey != status.Slug
		responseChanged = meta.Response != response

		if in.CategorySet {
			catID, err := s.resolveCategoryID(ctx, q, in.CategoryID)
			if err != nil {
				return err
			}
			if catID != meta.CategoryID {
				if err := q.SetPostCategory(ctx, db.SetPostCategoryParams{CategoryID: catID, ID: id}); err != nil {
					return err
				}
			}
		}

		if statusChanged || responseChanged {
			responseBy := meta.ResponseBy
			if responseChanged {
				if response == "" {
					responseBy = sql.NullInt64{}
				} else {
					responseBy = nullInt(admin.ID)
				}
			}
			if err := q.SetPostStatus(ctx, db.SetPostStatusParams{
				Status: string(kind), StatusKey: nullString(status.Slug),
				Response: response, ResponseBy: responseBy, ID: id,
			}); err != nil {
				return err
			}
		}

		// Anything not Done removes the public release note. Publishing is
		// explicit: a false/missing flag never removes an existing entry.
		if kind != KindDone {
			return q.UnpublishPostChangelog(ctx, id)
		}
		if in.PublishChangelog != nil && *in.PublishChangelog {
			return q.PublishPostChangelog(ctx, db.PublishPostChangelogParams{
				ChangelogPublishedAt: nullInt(s.Now().Unix()), ID: id,
			})
		}
		return nil
	}); err != nil {
		return nil, NotifyReport{}, err
	}

	notifyCtx, cancel := detach(ctx)
	defer cancel()
	var report NotifyReport
	if statusChanged {
		s.createStatusNotifications(notifyCtx, admin, id, status)
		report = s.notifyStatusChange(notifyCtx, admin, id, meta.Title, status, response)
		postURL := fmt.Sprintf("%s/p/%d-%s", s.opts.BaseURL, id, Slug(meta.Title))
		s.emitWebhook(notifyCtx, "post.status_changed", postURL,
			fmt.Sprintf("[%s] Status changed to %s: %s", s.SiteNameCtx(notifyCtx), statusDisplayName(status), meta.Title),
			&webhook.PostPayload{
				ID:       id,
				Title:    meta.Title,
				Status:   status.Kind,
				Response: response,
				Author:   displayName(admin.Name),
			}, nil)
	} else if responseChanged && response != "" {
		s.createResponseNotifications(notifyCtx, admin, id)
		report = s.notifyResponseChange(notifyCtx, admin, id, meta.Title, response)
	}

	p, err := s.GetPost(ctx, admin, id)
	if err == nil {
		report.ChangelogPublished = p.ChangelogPublishedAt != nil
	}
	return p, report, err
}

func (s *Service) SetPostCategory(ctx context.Context, admin *User, id int64, categoryID *int64) (*Post, error) {
	if !admin.Admin() {
		return nil, ErrForbidden
	}
	err := s.store.Tx(ctx, func(q *db.Queries) error {
		meta, err := q.GetPostMeta(ctx, id)
		if isNoRows(err) {
			return ErrPostNotFound
		}
		if err != nil {
			return err
		}
		catID, err := s.resolveCategoryID(ctx, q, categoryID)
		if err != nil {
			return err
		}
		if catID != meta.CategoryID {
			return q.SetPostCategory(ctx, db.SetPostCategoryParams{
				CategoryID: catID, ID: id,
			})
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return s.GetPost(ctx, admin, id)
}

// MergePost merges sourceID into targetID, transferring unique votes and locking sourceID.
func (s *Service) MergePost(ctx context.Context, admin *User, sourceID, targetID int64) (*Post, error) {
	if !admin.Admin() {
		return nil, ErrForbidden
	}
	if sourceID == targetID {
		return nil, invalid("cannot_merge_self", "You cannot merge an idea into itself.")
	}
	err := s.store.Tx(ctx, func(q *db.Queries) error {
		src, err := q.GetPostMeta(ctx, sourceID)
		if isNoRows(err) {
			return ErrPostNotFound
		}
		if err != nil {
			return err
		}
		dst, err := q.GetPostMeta(ctx, targetID)
		if isNoRows(err) {
			return ErrPostNotFound
		}
		if err != nil {
			return err
		}
		if src.MergedIntoID.Valid || dst.MergedIntoID.Valid {
			return invalid("already_merged", "One of these ideas has already been merged.")
		}
		// Keep the graph one level deep: anything already merged into the source
		// now points straight at the new target. This also makes delete/cascade
		// and GetPost's single join correct for every historical merge.
		if err := q.FlattenMergedInto(ctx, db.FlattenMergedIntoParams{
			TargetID: nullInt(targetID),
			SourceID: nullInt(sourceID),
		}); err != nil {
			return err
		}
		// Imported ideas keep their vote total without vote rows, so a
		// recalculation would erase it. Add the source total minus the voters
		// who already count for the target.
		overlap, err := q.CountVoteOverlap(ctx, db.CountVoteOverlapParams{
			SourceID: sourceID, TargetID: targetID,
		})
		if err != nil {
			return err
		}
		if err := q.MergeVotes(ctx, db.MergeVotesParams{TargetID: targetID, SourceID: sourceID}); err != nil {
			return err
		}
		if delta := src.VoteCount - overlap; delta != 0 {
			if _, err := addVoteCount(ctx, q, targetID, dst.VoteCount, delta); err != nil {
				return err
			}
		}
		// Followers belong to the surviving idea, not the duplicate.
		if err := q.CopyPostFollows(ctx, db.CopyPostFollowsParams{TargetID: targetID, SourceID: sourceID}); err != nil {
			return err
		}
		if err := q.DeletePostFollows(ctx, sourceID); err != nil {
			return err
		}
		// A hidden duplicate is not a shipped release note.
		if err := q.UnpublishPostChangelog(ctx, sourceID); err != nil {
			return err
		}
		return q.SetPostMergedInto(ctx, db.SetPostMergedIntoParams{
			MergedIntoID: nullInt(targetID),
			ID:           sourceID,
		})
	})
	if err != nil {
		return nil, err
	}
	return s.GetPost(ctx, admin, sourceID)
}

// sendAuthorReceipt closes the loop at minute zero: the person who shared an
// idea gets a link and a promise that we'll write when it moves.
func (s *Service) sendAuthorReceipt(ctx context.Context, actor *User, p *Post, onBehalf bool) {
	// An admin posting their own idea does not need a receipt from themselves.
	if !onBehalf && actor.Admin() {
		return
	}
	author, err := s.store.GetUserByID(ctx, p.Author.ID)
	if err != nil {
		s.log.Error("load receipt recipient", "post", p.ID, "err", err)
		return
	}
	postURL := fmt.Sprintf("%s/p/%d-%s", s.opts.BaseURL, p.ID, p.Slug)
	subject, body := newPostReceiptEmail(parseLang(author.Lang), s.SiteNameCtx(ctx), p.Title, postURL)
	if err := s.mail.Send(ctx, mailer.Message{To: author.Email, Subject: subject, Body: body}); err != nil {
		s.log.Error("send author receipt", "post", p.ID, "err", err)
	}
}

func (s *Service) notifyNewPost(ctx context.Context, author *User, p *Post) {
	postURL := fmt.Sprintf("%s/p/%d-%s", s.opts.BaseURL, p.ID, p.Slug)
	site := s.SiteNameCtx(ctx)
	if s.notifyAdminsEnabled(ctx) {
		admins, err := s.store.ListAdmins(ctx)
		if err != nil {
			s.log.Error("list admins", "post", p.ID, "err", err)
		} else {
			for _, a := range admins {
				if a.ID == author.ID || a.NotifyStatus == 0 {
					continue
				}
				unsub := s.UnsubscribeURL(a.ID)
				subject, body := newPostAdminEmail(parseLang(a.Lang), site, p.Author.Name, p.Title, p.Body, postURL, unsub)
				_ = s.mail.Send(ctx, mailer.Message{To: a.Email, Subject: subject, Body: body})
			}
		}
	}
	catName := ""
	if p.Category != nil {
		catName = p.Category.Name
	}
	s.emitWebhook(ctx, "post.created", postURL,
		fmt.Sprintf("[%s] New feedback from %s: %s", site, p.Author.Name, p.Title),
		&webhook.PostPayload{
			ID:       p.ID,
			Title:    p.Title,
			Status:   string(p.StatusKind),
			Author:   p.Author.Name,
			Votes:    p.Votes,
			Category: catName,
		}, nil)
}

// NotifyReport is the outcome of a status-change broadcast: how many emails
// were queued for delivery and how many could not be queued.
type NotifyReport struct {
	Notified           int  `json:"notified"`
	Failed             int  `json:"failed"`
	ChangelogPublished bool `json:"changelogPublished"`
}

// notifyStatusChange emails the author and everyone who voted (respecting the
// notify preference). Messages are written to the durable outbox in this
// request, so a crash cannot drop them; SMTP delivery happens in the worker.
func (s *Service) notifyStatusChange(ctx context.Context, admin *User, id int64, title string, status db.Status, response string) NotifyReport {
	return s.notifySubscribers(ctx, admin, id, title, func(l lang, site, link, unsubscribe string) (string, string) {
		return statusEmail(l, site, title, StatusKind(status.Kind), status.Name, response, link, unsubscribe)
	})
}

// notifyResponseChange emails the same audience when only the official
// response changed. No webhook: post.status_changed would be a lie.
func (s *Service) notifyResponseChange(ctx context.Context, admin *User, id int64, title, response string) NotifyReport {
	return s.notifySubscribers(ctx, admin, id, title, func(l lang, site, link, unsubscribe string) (string, string) {
		return responseEmail(l, site, title, response, link, unsubscribe)
	})
}

type emailBuilder func(l lang, site, link, unsubscribe string) (subject, body string)

func (s *Service) notifySubscribers(ctx context.Context, admin *User, id int64, title string, build emailBuilder) NotifyReport {
	subs, err := s.store.ListSubscribers(ctx, id)
	if err != nil {
		s.log.Error("list subscribers", "post", id, "err", err)
		return NotifyReport{}
	}
	site := s.SiteNameCtx(ctx)
	link := fmt.Sprintf("%s/p/%d-%s", s.opts.BaseURL, id, Slug(title))
	msgs := make([]mailer.Message, 0, len(subs))
	for _, sub := range subs {
		if sub.Email == admin.Email {
			continue
		}
		unsubscribe := s.UnsubscribeURL(sub.ID)
		subject, body := build(parseLang(sub.Lang), site, link, unsubscribe)
		msgs = append(msgs, mailer.Message{To: sub.Email, Subject: subject, Body: body})
	}
	if len(msgs) == 0 {
		return NotifyReport{}
	}

	// Bound the enqueue work even when the database is slow.
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 15*time.Second)
	defer cancel()
	var (
		mu  sync.Mutex
		wg  sync.WaitGroup
		rep NotifyReport
		sem = make(chan struct{}, 4) // a few connections at a time, not one per recipient
	)
	for _, m := range msgs {
		wg.Add(1)
		sem <- struct{}{}
		go func(m mailer.Message) {
			defer wg.Done()
			defer func() { <-sem }()
			if err := s.mail.Send(ctx, m); err != nil {
				s.log.Error("send update email", "to", m.To, "err", err)
				mu.Lock()
				rep.Failed++
				mu.Unlock()
				return
			}
			mu.Lock()
			rep.Notified++
			mu.Unlock()
		}(m)
	}
	wg.Wait()
	return rep
}

type RoadmapCounts struct {
	Planned    int64 `json:"planned"`
	InProgress int64 `json:"inProgress"`
	Done       int64 `json:"done"`
	Declined   int64 `json:"declined"`
}

type Roadmap struct {
	Planned    []Post `json:"planned"`
	InProgress []Post `json:"inProgress"`
	Done       []Post `json:"done"`
	// Declined ideas, newest decision first: members see the reason instead of
	// wondering why an idea vanished from the board's open list.
	Declined []Post        `json:"declined"`
	Counts   RoadmapCounts `json:"counts"`
}

func (s *Service) Roadmap(ctx context.Context, viewer *User) (*Roadmap, error) {
	list := func(kind StatusKind, sort string, limit int) ([]Post, error) {
		rows, err := s.store.ListPosts(ctx, store.ListParams{
			Sort: sort, StatusKinds: []string{string(kind)}, Limit: limit, ViewerID: viewerID(viewer),
		})
		return fromSummaries(rows), err
	}
	var (
		r   Roadmap
		err error
	)
	// Planned and in progress are ranked by demand; done reads as a changelog,
	// so it shows the most recently shipped ideas, not the most popular ones.
	if r.Planned, err = list(KindPlanned, "", roadmapLimit); err != nil {
		return nil, err
	}
	if r.InProgress, err = list(KindInProgress, "", roadmapLimit); err != nil {
		return nil, err
	}
	if r.Done, err = list(KindDone, "updated", roadmapDoneLimit); err != nil {
		return nil, err
	}
	if r.Counts.Planned, err = s.store.CountPostsByStatusKind(ctx, string(KindPlanned)); err != nil {
		return nil, err
	}
	if r.Counts.InProgress, err = s.store.CountPostsByStatusKind(ctx, string(KindInProgress)); err != nil {
		return nil, err
	}
	if r.Declined, err = list(KindDeclined, "updated", roadmapDoneLimit); err != nil {
		return nil, err
	}
	if r.Counts.Done, err = s.store.CountPostsByStatusKind(ctx, string(KindDone)); err != nil {
		return nil, err
	}
	if r.Counts.Declined, err = s.store.CountPostsByStatusKind(ctx, string(KindDeclined)); err != nil {
		return nil, err
	}
	// Cards show the team's official response, so members see the plan or the
	// reason without opening each idea. One query for every column.
	var ids []int64
	for _, col := range [][]Post{r.Planned, r.InProgress, r.Done, r.Declined} {
		for _, p := range col {
			ids = append(ids, p.ID)
		}
	}
	resp, err := s.store.PostResponses(ctx, ids)
	if err != nil {
		return nil, err
	}
	for _, col := range [][]Post{r.Planned, r.InProgress, r.Done, r.Declined} {
		for i := range col {
			col[i].Response = resp[col[i].ID]
		}
	}
	return &r, nil
}

type Activity struct {
	Submitted []Post `json:"submitted"`
	Voted     []Post `json:"voted"`
}

func (s *Service) UserActivity(ctx context.Context, u *User) (*Activity, error) {
	if u == nil {
		return nil, ErrUnauthorized
	}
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
