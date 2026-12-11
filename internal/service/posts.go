package service

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"
	"sync"
	"time"

	mailer "wada-feedback/internal/mail"
	"wada-feedback/internal/store"
	"wada-feedback/internal/webhook"
)

const (
	pageSize          = 20
	trendingWindow    = 14 * 24 * time.Hour
	minTitleLen       = 5
	maxTitleLen       = 120
	maxBodyLen        = 5000
	maxPostsPerHour   = 10
	roadmapLimit      = 50
	roadmapDoneLimit  = 8
	activityLimit     = 50
	changelogLimit    = 50
	maxCommentLen     = 2000
	CommentEditWindow = 15 * time.Minute
	commentsPageSize  = 50
	notifPageSize     = 50
)

type PostRef struct {
	ID    int64  `json:"id"`
	Slug  string `json:"slug"`
	Title string `json:"title"`
}

type Post struct {
	ID                   int64        `json:"id"`
	Slug                 string       `json:"slug"`
	Title                string       `json:"title"`
	Body                 string       `json:"body,omitempty"`
	Status               Status       `json:"status"`
	StatusName           string       `json:"statusName,omitempty"`
	StatusKind           StatusKind   `json:"statusKind"`
	Category             *Category    `json:"category,omitempty"`
	MergedInto           *PostRef     `json:"mergedInto,omitempty"`
	Response             string       `json:"response,omitempty"`
	ResponseBy           string       `json:"responseBy,omitempty"`
	Votes                int64        `json:"votes"`
	Comments             int64        `json:"comments"`
	Voted                bool         `json:"voted"`
	Following            bool         `json:"following"`
	Author               Author       `json:"author"`
	Attachments          []Attachment `json:"attachments,omitempty"`
	CreatedAt            time.Time    `json:"createdAt"`
	UpdatedAt            time.Time    `json:"updatedAt,omitzero"`
	ChangelogPublishedAt *time.Time   `json:"changelogPublishedAt,omitempty"`
}

type CreatePostInput struct {
	Title, Body, OnBehalfOfEmail, OnBehalfOfName string
	SubmissionID                                 string
	CategoryID                                   *int64
	AttachmentIDs                                []int64
}

type UpdatePostInput struct {
	Title, Body   string
	CategoryID    *int64
	CategorySet   bool
	AttachmentIDs *[]int64
}

type PostPage struct {
	Posts      []Post `json:"posts"`
	NextCursor string `json:"nextCursor,omitempty"`
}

type ListInput struct {
	Sort, Status, StatusKind, Category, Query, Cursor string
	Mine                                              bool
}

func viewerID(u *User) int64 {
	if u == nil {
		return 0
	}
	return u.ID
}

func postStatusSlug(m store.PostMeta) string {
	if m.StatusKey.Valid {
		return m.StatusKey.String
	}
	return m.Status
}

func nullInt(v int64) sql.NullInt64 { return sql.NullInt64{Int64: v, Valid: true} }

func optCat(id sql.NullInt64, slug, name string) *Category {
	if id.Valid && slug != "" {
		return &Category{ID: id.Int64, Slug: slug, Name: name}
	}
	return nil
}

func fromSummary(p store.PostSummary) Post {
	return Post{
		ID: p.ID, Slug: Slug(p.Title), Title: p.Title, Status: Status(p.StatusKey), StatusName: p.StatusName,
		StatusKind: StatusKind(p.StatusKind), Category: optCat(p.CategoryID, p.CategorySlug, p.CategoryName),
		Response: p.Response, Votes: p.VoteCount, Comments: p.CommentCount, Voted: p.Voted, Following: p.IsFollowing,
		Author: Author{Name: displayName(p.AuthorName)}, CreatedAt: unix(p.CreatedAt), UpdatedAt: unix(p.UpdatedAt),
	}
}

func fromSummaries(ps []store.PostSummary) []Post { return mapSlice(ps, fromSummary) }

func loadPostMeta(ctx context.Context, q *store.Queries, id int64) (store.PostMeta, error) {
	m, err := q.GetPostMeta(ctx, id)
	return m, orNotFound(err, ErrPostNotFound)
}

func detailToPost(r store.PostDetail, atts []store.Attachment, full bool) Post {
	p := Post{
		ID: r.ID, Slug: Slug(r.Title), Title: r.Title, Body: r.Body,
		Status: Status(r.StatusKey), StatusName: r.StatusName, StatusKind: StatusKind(r.Status),
		Category: optCat(r.CategoryID, r.CategorySlug, r.CategoryName), Response: r.Response,
		Votes: r.VoteCount, Comments: r.CommentCount, Voted: r.Voted, Following: r.IsFollowing,
		Author: Author{ID: r.AuthorID, Name: displayName(r.AuthorName)}, Attachments: toAttachments(atts), CreatedAt: unix(r.CreatedAt),
	}
	if full {
		p.UpdatedAt = unix(r.UpdatedAt)
		if r.MergedIntoID.Valid && r.MergedIntoTitle != "" {
			p.MergedInto = &PostRef{ID: r.MergedIntoID.Int64, Slug: Slug(r.MergedIntoTitle), Title: r.MergedIntoTitle}
		}
		if r.Response != "" {
			p.ResponseBy = r.ResponseByName
		}
	}
	if r.ChangelogPublishedAt.Valid {
		t := unix(r.ChangelogPublishedAt.Int64)
		p.ChangelogPublishedAt = &t
	}
	return p
}

func (s *Service) adminPostTx(ctx context.Context, admin *User, id int64, fn func(*store.Queries, store.PostMeta) error) (*Post, error) {
	if err := s.adminTx(ctx, admin, func(q *store.Queries) error {
		meta, err := loadPostMeta(ctx, q, id)
		if err != nil {
			return err
		}
		return fn(q, meta)
	}); err != nil {
		return nil, err
	}
	return s.GetPost(ctx, admin, id)
}

func (s *Service) ListPosts(ctx context.Context, viewer *User, in ListInput) (*PostPage, error) {
	p := store.ListParams{
		Sort: "top", CategorySlug: strings.TrimSpace(in.Category),
		Query: in.Query, Limit: pageSize + 1, ViewerID: viewerID(viewer),
	}
	if in.Sort == "new" || in.Sort == "trending" {
		p.Sort = in.Sort
	}
	var trendBucket int64
	if p.Sort == "trending" {
		now := s.Now()
		trendBucket, p.TrendingSince = now.Unix(), now.Add(-trendingWindow).Unix()
	}
	if in.Mine {
		if viewer == nil {
			return &PostPage{Posts: []Post{}}, nil
		}
		p.Mine = true
	}
	key := fmt.Sprintf("lp:%d:%s:%v:%s:%s:%s:%s:%s:%d",
		p.ViewerID, p.Sort, p.Mine, in.Status, in.StatusKind, p.CategorySlug, p.Query, in.Cursor, trendBucket)
	return cachedGetIf(s, key, func() (*PostPage, bool, error) {
		if in.Status != "" {
			if _, err := s.store.GetStatus(ctx, in.Status); err != nil {
				return nil, false, orNotFound(err, invalid("invalid_status", "Unknown status."))
			}
			p.StatusKeys = []string{in.Status}
		}
		if in.StatusKind != "" {
			kind := StatusKind(in.StatusKind)
			if !kind.Valid() {
				return nil, false, invalid("invalid_status", "Unknown status.")
			}
			p.StatusKinds = []string{string(kind)}
		}
		var seen []int64
		legacyTop := false
		if in.Cursor != "" {
			ids, isSeen, err := decodeSeenCursor(in.Cursor)
			if isSeen {
				if err != nil || p.Sort == "new" {
					return nil, false, invalid("invalid_cursor", "Invalid page cursor.")
				}
				seen, p.ExcludeIDs = ids, ids
			} else if p.Sort == "trending" {
				return nil, false, invalid("invalid_cursor", "Invalid page cursor.")
			} else {
				a, b, ok := strings.Cut(in.Cursor, ":")
				av, aerr := strconv.ParseInt(a, 10, 64)
				bv, berr := strconv.ParseInt(b, 10, 64)
				if !ok || aerr != nil || berr != nil || av < 0 || bv <= 0 {
					return nil, false, invalid("invalid_cursor", "Invalid page cursor.")
				}
				if p.Sort == "new" {
					p.AfterCreatedAt, p.AfterID = av, bv
				} else {
					p.AfterVotes, p.AfterID, legacyTop = av, bv, true
				}
			}
		}
		rows, err := s.store.ListPosts(ctx, p)
		if err != nil {
			return nil, false, err
		}
		page := &PostPage{}
		if len(rows) > pageSize {
			rows = rows[:pageSize]
			last := rows[len(rows)-1]
			switch {
			case p.Sort == "new":
				page.NextCursor = fmt.Sprintf("%d:%d", last.CreatedAt, last.ID)
			case legacyTop:
				page.NextCursor = fmt.Sprintf("%d:%d", last.VoteCount, last.ID)
			default:
				for _, row := range rows {
					seen = append(seen, row.ID)
				}
				next, err := encodeSeenCursor(seen)
				if err != nil && !errors.Is(err, errBadCursor) {
					return nil, false, err
				}
				page.NextCursor = next
			}
		}
		page.Posts = fromSummaries(rows)
		return page, !legacyTop, nil
	})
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
	vid := viewerID(viewer)
	return cachedGet(s, fmt.Sprintf("post:%d:%d", vid, id), func() (*Post, error) {
		r, err := s.store.GetPost(ctx, vid, id)
		if err != nil {
			return nil, orNotFound(err, ErrPostNotFound)
		}
		atts, err := s.store.ListPostAttachments(ctx, id)
		if err != nil {
			return nil, err
		}
		p := detailToPost(r, atts, true)
		return &p, nil
	})
}

type ChangelogPage struct {
	Posts   []Post `json:"posts"`
	HasMore bool   `json:"hasMore"`
}

func (s *Service) Changelog(ctx context.Context) (*ChangelogPage, error) {
	return cachedGet(s, "changelog", func() (*ChangelogPage, error) {
		rows, err := s.store.ListChangelog(ctx, changelogLimit+1)
		if err != nil {
			return nil, err
		}
		hasMore := len(rows) > changelogLimit
		if hasMore {
			rows = rows[:changelogLimit]
		}
		ids := mapSlice(rows, func(r store.PostDetail) int64 { return r.ID })
		attMap, err := s.store.ListAttachmentsByPosts(ctx, ids)
		if err != nil {
			return nil, err
		}
		out := make([]Post, len(rows))
		for i, r := range rows {
			out[i] = detailToPost(r, attMap[r.ID], false)
		}
		return &ChangelogPage{Posts: out, HasMore: hasMore}, nil
	})
}

func (s *Service) SetChangelogPublished(ctx context.Context, admin *User, id int64, published bool) (*Post, error) {
	var wasPublished bool
	p, err := s.adminPostTx(ctx, admin, id, func(q *store.Queries, meta store.PostMeta) error {
		now := s.Now().Unix()
		wasPublished = meta.ChangelogPublishedAt.Valid
		if !published {
			if !wasPublished {
				return nil
			}
			if err := q.UnpublishPostChangelog(ctx, id); err != nil {
				return err
			}
			return q.InsertPostEvent(ctx, id, admin.ID, "changelog", "", "", "unpublished", "", now)
		}
		if meta.MergedIntoID.Valid {
			return ErrPostMerged
		}
		if StatusKind(meta.Status) != KindDone {
			return ErrPostNotDone
		}
		if cleanText(meta.Response) == "" {
			return invalid("empty_response", "Add an official response before publishing to the changelog.")
		}
		if wasPublished {
			return nil
		}
		if err := q.PublishPostChangelog(ctx, now, id); err != nil {
			return err
		}
		return q.InsertPostEvent(ctx, id, admin.ID, "changelog", "", "", "published", "", now)
	})
	if err != nil {
		return nil, err
	}
	if published && !wasPublished {
		notifyCtx, cancel := detach(ctx)
		defer cancel()
		s.announceChangelog(notifyCtx, admin, p.ID, p.Title, p.Response, p.Status)
	}
	return p, nil
}

func validatePost(title, body string) (string, string, error) {
	title, body = cleanLine(title), cleanText(body)
	if n := runeLen(title); n < minTitleLen || n > maxTitleLen {
		return "", "", invalid("invalid_title", fmt.Sprintf("Please give your idea a title between %d and %d characters.", minTitleLen, maxTitleLen))
	}
	if runeLen(body) > maxBodyLen {
		return "", "", invalid("invalid_body", fmt.Sprintf("Please keep the description under %d characters.", maxBodyLen))
	}
	return title, body, nil
}

func (s *Service) resolveCategoryID(ctx context.Context, q *store.Queries, id *int64) (sql.NullInt64, error) {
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
	if err := requireUser(u); err != nil {
		return nil, err
	}
	if len(in.SubmissionID) > 64 {
		return nil, invalid("invalid_submission_id", "Invalid submission ID.")
	}
	title, body, err := validatePost(in.Title, in.Body)
	if err != nil {
		return nil, err
	}
	onBehalfEmail, onBehalfName := strings.TrimSpace(in.OnBehalfOfEmail), cleanLine(in.OnBehalfOfName)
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
	var replay bool
	if err := s.store.Tx(ctx, func(q *store.Queries) error {
		if in.SubmissionID != "" {
			existing, err := q.GetPostSubmission(ctx, u.ID, in.SubmissionID)
			if err == nil {
				if !existing.Valid {
					return ErrPostNotFound
				}
				id, replay = existing.Int64, true
				return nil
			}
			if !isNoRows(err) {
				return err
			}
		}
		if !u.Admin() {
			if n, err := q.CountPostsByAuthorSince(ctx, u.ID, s.Now().Add(-time.Hour).Unix()); err != nil {
				return err
			} else if n >= maxPostsPerHour {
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
				if target, err = q.CreateUser(ctx, onBehalfEmail, "member", string(parseLang(u.Lang))); err != nil {
					return err
				}
			} else if err != nil {
				return err
			}
			if onBehalfName != "" && target.Name == "" {
				if target, err = q.UpdateUserName(ctx, onBehalfName, target.ID); err != nil {
					return err
				}
			}
			authorID = target.ID
		}
		status, err := q.GetDefaultStatus(ctx)
		if isNoRows(err) {
			return invalid("invalid_status", "No open status is configured.")
		} else if err != nil {
			return err
		}
		if id, err = q.CreatePost(ctx, authorID, catID, title, body, status.Kind, status.Slug); err != nil {
			return err
		}
		if err := q.InsertCreatedEvent(ctx, id, u.ID, status.Slug, status.Kind); err != nil {
			return err
		}
		if err := attachIDsToPost(ctx, q, id, u.ID, in.AttachmentIDs); err != nil {
			return err
		}
		if _, err = q.InsertVote(ctx, id, authorID); err != nil {
			return err
		}
		if _, err = q.AddVoteCount(ctx, 1, id); err != nil {
			return err
		}
		if in.SubmissionID != "" {
			return q.RecordPostSubmission(ctx, u.ID, in.SubmissionID, id)
		}
		return nil
	}); err != nil {
		return nil, err
	}
	post, err := s.GetPost(ctx, u, id)
	if err != nil || replay {
		return post, err
	}
	sideCtx, cancel := detach(ctx)
	defer cancel()
	s.sendAuthorReceipt(sideCtx, u, post, onBehalfEmail != "")
	s.notifyNewPost(sideCtx, u, post)
	return post, nil
}

func (s *Service) editablePost(ctx context.Context, q *store.Queries, u *User, id int64, allowAdmin bool) (store.PostMeta, error) {
	meta, err := loadPostMeta(ctx, q, id)
	if err != nil || (allowAdmin && u.Admin()) {
		return meta, err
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
	if err := requireUser(u); err != nil {
		return nil, err
	}
	title, body, err := validatePost(in.Title, in.Body)
	if err != nil {
		return nil, err
	}
	var removedFiles []string
	if err := s.store.Tx(ctx, func(q *store.Queries) error {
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
		if err := q.UpdatePost(ctx, title, body, catID, id); err != nil {
			return err
		}
		if in.AttachmentIDs == nil {
			return nil
		}
		wanted := dedupeIDs(*in.AttachmentIDs)
		if len(wanted) > maxPostAttachments {
			return invalid("too_many_images", fmt.Sprintf("You can attach up to %d images per idea.", maxPostAttachments))
		}
		existing, err := q.ListPostAttachments(ctx, id)
		if err != nil {
			return err
		}
		keep, existingSet := make(map[int64]bool, len(wanted)), make(map[int64]bool, len(existing))
		for _, wid := range wanted {
			keep[wid] = true
		}
		for _, ex := range existing {
			existingSet[ex.ID] = true
			if !keep[ex.ID] {
				if _, err := q.DeletePostAttachment(ctx, ex.ID, id); err != nil {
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
	}); err != nil {
		return nil, err
	}
	s.removeFiles(removedFiles)
	return s.GetPost(ctx, u, id)
}

func (s *Service) DeletePost(ctx context.Context, u *User, id int64) error {
	if err := requireUser(u); err != nil {
		return err
	}
	var files []string
	if err := s.store.Tx(ctx, func(q *store.Queries) error {
		if _, err := s.editablePost(ctx, q, u, id, true); err != nil {
			return err
		}
		sources, err := q.ListMergedSourceIDs(ctx, id)
		if err != nil {
			return err
		}
		if len(sources) > 0 && !u.Admin() {
			return ErrPostHasMerged
		}
		for _, pid := range append(sources, id) {
			got, err := q.ListAttachmentFilenamesByPost(ctx, pid)
			if err != nil {
				return err
			}
			files = append(files, got...)
			if err := q.DeletePost(ctx, pid); err != nil {
				return err
			}
		}
		return nil
	}); err != nil {
		return err
	}
	s.removeFiles(files)
	return nil
}

type StatusUpdate struct {
	Status            Status
	Response          string
	CategoryID        *int64
	CategorySet       bool
	PublishChangelog  *bool
	ExpectedUpdatedAt int64
}

func (s *Service) UpdateStatus(ctx context.Context, admin *User, id int64, in StatusUpdate) (*Post, NotifyReport, error) {
	if err := requireAdmin(admin); err != nil {
		return nil, NotifyReport{}, err
	}
	response := cleanText(in.Response)
	if runeLen(response) > maxBodyLen {
		return nil, NotifyReport{}, invalid("invalid_response", fmt.Sprintf("Please keep the response under %d characters.", maxBodyLen))
	}
	var (
		meta                           store.PostMeta
		status                         store.Status
		statusChanged, responseChanged bool
		publishedNow                   bool
	)
	if err := s.store.Tx(ctx, func(q *store.Queries) error {
		now := s.Now().Unix()
		var err error
		if meta, err = loadPostMeta(ctx, q, id); err != nil {
			return err
		}
		if meta.MergedIntoID.Valid {
			return ErrPostMerged
		}
		if in.ExpectedUpdatedAt != 0 && meta.UpdatedAt != in.ExpectedUpdatedAt {
			return ErrPostChanged
		}
		if status, err = q.GetStatus(ctx, string(in.Status)); isNoRows(err) {
			return invalid("invalid_status", "Unknown status.")
		} else if err != nil {
			return err
		}
		kind := StatusKind(status.Kind)
		if in.PublishChangelog != nil && *in.PublishChangelog && kind != KindDone {
			return ErrPostNotDone
		}
		if kind == KindDone && response == "" && (meta.ChangelogPublishedAt.Valid || (in.PublishChangelog != nil && *in.PublishChangelog)) {
			return invalid("empty_response", "Add an official response before publishing to the changelog.")
		}
		curKey := postStatusSlug(meta)
		statusChanged, responseChanged = curKey != status.Slug, meta.Response != response
		if in.CategorySet {
			catID, err := s.resolveCategoryID(ctx, q, in.CategoryID)
			if err != nil {
				return err
			}
			if catID != meta.CategoryID {
				if err := q.SetPostCategory(ctx, catID, id); err != nil {
					return err
				}
			}
		}
		if statusChanged || responseChanged {
			responseBy := meta.ResponseBy
			if responseChanged {
				responseBy = sql.NullInt64{}
				if response != "" {
					responseBy = nullInt(admin.ID)
				}
			}
			if err := q.SetPostStatus(ctx, string(kind), status.Slug, response, responseBy, id); err != nil {
				return err
			}
			if statusChanged {
				if err := q.InsertPostEvent(ctx, id, admin.ID, "status", curKey, meta.Status, status.Slug, status.Kind, now); err != nil {
					return err
				}
			}
			if responseChanged {
				eventKind := "response"
				if response == "" {
					eventKind = "response_cleared"
				}
				if err := q.InsertPostEvent(ctx, id, admin.ID, eventKind, "", "", "", "", now); err != nil {
					return err
				}
			}
		}
		if kind != KindDone {
			if meta.ChangelogPublishedAt.Valid {
				if err := q.InsertPostEvent(ctx, id, admin.ID, "changelog", "", "", "unpublished", "", now); err != nil {
					return err
				}
			}
			return q.UnpublishPostChangelog(ctx, id)
		}
		if in.PublishChangelog != nil && *in.PublishChangelog {
			publishedNow = !meta.ChangelogPublishedAt.Valid
			if err := q.PublishPostChangelog(ctx, now, id); err != nil {
				return err
			}
			if publishedNow {
				return q.InsertPostEvent(ctx, id, admin.ID, "changelog", "", "", "published", "", now)
			}
		}
		return nil
	}); err != nil {
		return nil, NotifyReport{}, err
	}

	notifyCtx, cancel := detach(ctx)
	defer cancel()
	var report NotifyReport
	if statusChanged {
		s.createPostNotifications(notifyCtx, admin, id, status.Slug)
		report = s.notifySubscribers(notifyCtx, admin, id, meta.Title, func(l lang, site, link, unsub string) (string, string) {
			return statusEmail(l, site, meta.Title, StatusKind(status.Kind), status.Name, response, link, unsub)
		})
		postURL := fmt.Sprintf("%s/p/%d-%s", s.opts.BaseURL, id, Slug(meta.Title))
		s.emitWebhook(notifyCtx, "post.status_changed", postURL,
			fmt.Sprintf("[%s] Status changed to %s: %s", s.SiteNameCtx(notifyCtx), statusDisplayName(status), meta.Title),
			&webhook.PostPayload{ID: id, Title: meta.Title, Status: status.Kind, Response: response, Author: displayName(admin.Name)}, nil)
	} else if responseChanged && response != "" {
		s.createPostNotifications(notifyCtx, admin, id, "")
		report = s.notifySubscribers(notifyCtx, admin, id, meta.Title, func(l lang, site, link, unsub string) (string, string) {
			return responseEmail(l, site, meta.Title, response, link, unsub)
		})
	}
	if publishedNow {
		// A status or response change already emailed subscribers; only the
		// changelog event is missing. Otherwise announce the publish itself.
		if statusChanged || (responseChanged && response != "") {
			s.emitChangelogWebhook(notifyCtx, admin, id, meta.Title, response)
		} else {
			s.announceChangelog(notifyCtx, admin, id, meta.Title, response, Status(status.Slug))
		}
	}
	p, err := s.GetPost(ctx, admin, id)
	if err == nil {
		report.ChangelogPublished = p.ChangelogPublishedAt != nil
	}
	return p, report, err
}

func (s *Service) MergePost(ctx context.Context, admin *User, sourceID, targetID int64) (*Post, error) {
	if err := requireAdmin(admin); err != nil {
		return nil, err
	}
	if sourceID == targetID {
		return nil, invalid("cannot_merge_self", "You cannot merge an idea into itself.")
	}
	if err := s.store.Tx(ctx, func(q *store.Queries) error {
		now := s.Now().Unix()
		src, err := loadPostMeta(ctx, q, sourceID)
		if err != nil {
			return err
		}
		dst, err := loadPostMeta(ctx, q, targetID)
		if err != nil {
			return err
		}
		if src.MergedIntoID.Valid || dst.MergedIntoID.Valid {
			return invalid("already_merged", "One of these ideas has already been merged.")
		}
		if err := q.FlattenMergedInto(ctx, targetID, sourceID); err != nil {
			return err
		}
		overlap, err := q.CountVoteOverlap(ctx, sourceID, targetID)
		if err != nil {
			return err
		}
		if err := q.MergeVotes(ctx, targetID, sourceID); err != nil {
			return err
		}
		if delta := src.VoteCount - overlap; delta != 0 {
			if _, err := addVoteCount(ctx, q, targetID, dst.VoteCount, delta); err != nil {
				return err
			}
		}
		for _, fn := range []func() error{
			func() error { return q.CopyPostFollows(ctx, targetID, sourceID) },
			func() error { return q.DeletePostFollows(ctx, sourceID) },
			func() error { return q.UnpublishPostChangelog(ctx, sourceID) },
			func() error { return q.SetPostMergedInto(ctx, targetID, sourceID) },
		} {
			if err := fn(); err != nil {
				return err
			}
		}
		if src.ChangelogPublishedAt.Valid {
			if err := q.InsertPostEvent(ctx, sourceID, admin.ID, "changelog", "", "", "unpublished", "", now); err != nil {
				return err
			}
		}
		return q.InsertPostEvent(ctx, sourceID, admin.ID, "merge", postStatusSlug(src), src.Status, "", "", now)
	}); err != nil {
		return nil, err
	}
	return s.GetPost(ctx, admin, sourceID)
}

func (s *Service) sendAuthorReceipt(ctx context.Context, actor *User, p *Post, onBehalf bool) {
	if !onBehalf && actor.Admin() {
		return
	}
	author, err := s.store.GetUserByID(ctx, p.Author.ID)
	if err != nil {
		s.log.Error("load receipt recipient", "post", p.ID, "err", err)
		return
	}
	if author.NotifyStatus == 0 {
		return
	}
	postURL := fmt.Sprintf("%s/p/%d-%s", s.opts.BaseURL, p.ID, p.Slug)
	subject, body := newPostReceiptEmail(parseLang(author.Lang), s.SiteNameCtx(ctx), p.Title, postURL)
	if err := s.mail.Send(ctx, mailer.Message{To: author.Email, Subject: subject, Body: body}); err != nil {
		s.log.Error("send author receipt", "post", p.ID, "err", err)
	}
}

func (s *Service) sendMailBatch(ctx context.Context, msgs []mailer.Message) NotifyReport {
	if len(msgs) == 0 {
		return NotifyReport{}
	}
	ctx, cancel := detach(ctx)
	defer cancel()
	if batch, ok := s.mail.(interface{ SendBatch(context.Context, []mailer.Message) error }); ok {
		if err := batch.SendBatch(ctx, msgs); err == nil {
			return NotifyReport{Notified: len(msgs)}
		}
	}
	var (
		mu  sync.Mutex
		wg  sync.WaitGroup
		rep NotifyReport
		sem = make(chan struct{}, 4)
	)
	for _, m := range msgs {
		wg.Add(1)
		sem <- struct{}{}
		go func(m mailer.Message) {
			defer wg.Done()
			defer func() { <-sem }()
			err := s.mail.Send(ctx, m)
			mu.Lock()
			if err != nil {
				s.log.Error("send update email", "to", m.To, "err", err)
				rep.Failed++
			} else {
				rep.Notified++
			}
			mu.Unlock()
		}(m)
	}
	wg.Wait()
	return rep
}

func (s *Service) notifyNewPost(ctx context.Context, actor *User, p *Post) {
	postURL := fmt.Sprintf("%s/p/%d-%s", s.opts.BaseURL, p.ID, p.Slug)
	site := s.SiteNameCtx(ctx)
	if s.notifyAdminsEnabled(ctx) {
		if admins, err := s.store.ListAdmins(ctx); err != nil {
			s.log.Error("list admins", "post", p.ID, "err", err)
		} else {
			var msgs []mailer.Message
			for _, a := range admins {
				if a.ID != actor.ID && a.ID != p.Author.ID && a.NotifyStatus != 0 {
					sub, body := newPostAdminEmail(parseLang(a.Lang), site, p.Author.Name, p.Title, p.Body, postURL, s.UnsubscribeURL(a.ID))
					msgs = append(msgs, mailer.Message{To: a.Email, Subject: sub, Body: body})
				}
			}
			s.sendMailBatch(ctx, msgs)
		}
	}
	catName := ""
	if p.Category != nil {
		catName = p.Category.Name
	}
	s.emitWebhook(ctx, "post.created", postURL, fmt.Sprintf("[%s] New feedback from %s: %s", site, p.Author.Name, p.Title),
		&webhook.PostPayload{ID: p.ID, Title: p.Title, Status: string(p.StatusKind), Author: p.Author.Name, Votes: p.Votes, Category: catName}, nil)
}

type NotifyReport struct {
	Notified           int  `json:"notified"`
	Failed             int  `json:"failed"`
	ChangelogPublished bool `json:"changelogPublished"`
}

func (s *Service) notifySubscribers(ctx context.Context, admin *User, id int64, title string, build func(lang, string, string, string) (string, string)) NotifyReport {
	subs, err := s.store.ListSubscribers(ctx, id)
	if err != nil {
		s.log.Error("list subscribers", "post", id, "err", err)
		return NotifyReport{}
	}
	site, link := s.SiteNameCtx(ctx), fmt.Sprintf("%s/p/%d-%s", s.opts.BaseURL, id, Slug(title))
	msgs := make([]mailer.Message, 0, len(subs))
	for _, sub := range subs {
		if sub.Email == admin.Email {
			continue
		}
		subject, body := build(parseLang(sub.Lang), site, link, s.UnsubscribeURL(sub.ID))
		msgs = append(msgs, mailer.Message{To: sub.Email, Subject: subject, Body: body})
	}
	return s.sendMailBatch(ctx, msgs)
}

func (s *Service) announceChangelog(ctx context.Context, admin *User, id int64, title, response string, status Status) {
	s.createPostNotifications(ctx, admin, id, string(status))
	s.notifySubscribers(ctx, admin, id, title, func(l lang, site, link, unsub string) (string, string) {
		return changelogEmail(l, site, title, response, s.opts.BaseURL+"/changelog", link, unsub)
	})
	s.emitChangelogWebhook(ctx, admin, id, title, response)
}

func (s *Service) emitChangelogWebhook(ctx context.Context, admin *User, id int64, title, response string) {
	postURL := fmt.Sprintf("%s/p/%d-%s", s.opts.BaseURL, id, Slug(title))
	s.emitWebhook(ctx, "changelog.published", postURL,
		fmt.Sprintf("[%s] What's new: %s", s.SiteNameCtx(ctx), title),
		&webhook.PostPayload{ID: id, Title: title, Status: string(KindDone), Response: response, Author: displayName(admin.Name)}, nil)
}

type RoadmapCounts struct {
	Planned    int64 `json:"planned"`
	InProgress int64 `json:"inProgress"`
	Done       int64 `json:"done"`
	Declined   int64 `json:"declined"`
}

type Roadmap struct {
	Planned    []Post        `json:"planned"`
	InProgress []Post        `json:"inProgress"`
	Done       []Post        `json:"done"`
	Declined   []Post        `json:"declined"`
	Counts     RoadmapCounts `json:"counts"`
}

func (s *Service) Roadmap(ctx context.Context, viewer *User) (*Roadmap, error) {
	vid := viewerID(viewer)
	return cachedGet(s, fmt.Sprintf("rm:%d", vid), func() (*Roadmap, error) {
		var r Roadmap
		for _, stage := range []struct {
			kind  StatusKind
			sort  string
			limit int
			dst   *[]Post
		}{
			{KindPlanned, "", roadmapLimit, &r.Planned},
			{KindInProgress, "", roadmapLimit, &r.InProgress},
			{KindDone, "updated", roadmapDoneLimit, &r.Done},
			{KindDeclined, "updated", roadmapDoneLimit, &r.Declined},
		} {
			rows, err := s.store.ListPosts(ctx, store.ListParams{
				Sort: stage.sort, StatusKinds: []string{string(stage.kind)}, Limit: stage.limit, ViewerID: vid, IncludeResponse: true,
			})
			if err != nil {
				return nil, err
			}
			*stage.dst = fromSummaries(rows)
		}
		counts, err := s.store.CountPostsByStage(ctx)
		if err != nil {
			return nil, err
		}
		r.Counts = RoadmapCounts{
			Planned: counts[string(KindPlanned)], InProgress: counts[string(KindInProgress)],
			Done: counts[string(KindDone)], Declined: counts[string(KindDeclined)],
		}
		return &r, nil
	})
}

type Activity struct {
	Submitted []Post `json:"submitted"`
	Voted     []Post `json:"voted"`
}

func (s *Service) UserActivity(ctx context.Context, u *User) (*Activity, error) {
	if err := requireUser(u); err != nil {
		return nil, err
	}
	submitted, err := s.store.ListSubmittedPosts(ctx, u.ID, activityLimit)
	if err != nil {
		return nil, err
	}
	voted, err := s.store.ListVotedPosts(ctx, u.ID, activityLimit)
	if err != nil {
		return nil, err
	}
	return &Activity{Submitted: fromSummaries(submitted), Voted: fromSummaries(voted)}, nil
}

type VoteResult struct {
	Voted bool  `json:"voted"`
	Votes int64 `json:"votes"`
}

func addVoteCount(ctx context.Context, q *store.Queries, id, current, delta int64) (int64, error) {
	if delta > 0 && current > math.MaxInt64-delta {
		delta = math.MaxInt64 - current
	}
	return q.AddVoteCount(ctx, delta, id)
}

func (s *Service) ToggleVote(ctx context.Context, u *User, postID int64) (*VoteResult, error) {
	if err := requireUser(u); err != nil {
		return nil, err
	}
	var res VoteResult
	if err := s.store.Tx(ctx, func(q *store.Queries) error {
		meta, err := loadPostMeta(ctx, q, postID)
		if err != nil {
			return err
		}
		if meta.MergedIntoID.Valid {
			return ErrPostMerged
		}
		if StatusKind(meta.Status).Closed() {
			return ErrPostClosed
		}
		removed, err := q.DeleteVote(ctx, postID, u.ID)
		if err != nil {
			return err
		}
		delta := int64(-1)
		if removed == 0 {
			if _, err := q.InsertVote(ctx, postID, u.ID); err != nil {
				return err
			}
			delta = 1
		}
		sources, err := q.ListMergedSourceIDs(ctx, postID)
		if err != nil {
			return err
		}
		for _, sid := range sources {
			if r, err := q.DeleteVote(ctx, sid, u.ID); err != nil {
				return err
			} else if r > 0 {
				if _, err := q.AddVoteCount(ctx, -r, sid); err != nil {
					return err
				}
			}
		}
		res.Voted = delta == 1
		res.Votes, err = addVoteCount(ctx, q, postID, meta.VoteCount, delta)
		return err
	}); err != nil {
		return nil, err
	}
	return &res, nil
}

type Comment struct {
	ID          int64        `json:"id"`
	PostID      int64        `json:"postId"`
	Body        string       `json:"body"`
	Author      Author       `json:"author"`
	Attachments []Attachment `json:"attachments,omitempty"`
	CreatedAt   time.Time    `json:"createdAt"`
	EditedAt    *time.Time   `json:"editedAt,omitempty"`
}

type CommentPage struct {
	Comments []Comment `json:"comments"`
	Next     string    `json:"next,omitempty"`
}

func (s *Service) ListComments(ctx context.Context, postID, before int64) (*CommentPage, error) {
	if _, err := s.store.GetPostMeta(ctx, postID); isNoRows(err) {
		return nil, ErrPostNotFound
	} else if err != nil {
		return nil, err
	}
	rows, err := s.store.ListComments(ctx, postID, before, commentsPageSize+1)
	if err != nil {
		return nil, err
	}
	page := &CommentPage{Comments: []Comment{}}
	if len(rows) > commentsPageSize {
		rows = rows[:commentsPageSize]
		page.Next = strconv.FormatInt(rows[len(rows)-1].ID, 10)
	}
	byComment := map[int64][]Attachment{}
	if len(rows) > 0 {
		attRows, err := s.store.ListCommentAttachmentsBetween(ctx, postID, rows[len(rows)-1].ID, rows[0].ID)
		if err != nil {
			return nil, err
		}
		for _, a := range attRows {
			if a.CommentID.Valid {
				byComment[a.CommentID.Int64] = append(byComment[a.CommentID.Int64], toAttachment(a))
			}
		}
	}
	page.Comments = make([]Comment, len(rows))
	for i, r := range rows {
		c := Comment{
			ID: r.ID, PostID: r.PostID, Body: r.Body, CreatedAt: unix(r.CreatedAt),
			Author: Author{ID: r.AuthorID, Name: displayName(r.AuthorName), IsAdmin: r.AuthorRole == "admin"}, Attachments: byComment[r.ID],
		}
		if r.EditedAt.Valid {
			t := unix(r.EditedAt.Int64)
			c.EditedAt = &t
		}
		page.Comments[len(rows)-1-i] = c
	}
	return page, nil
}

func validateCommentBody(raw string) (string, error) {
	body := cleanText(raw)
	if n := runeLen(body); n < 1 || n > maxCommentLen {
		return "", invalid("invalid_comment", fmt.Sprintf("Comments need between 1 and %d characters.", maxCommentLen))
	}
	return body, nil
}

func (s *Service) CreateComment(ctx context.Context, u *User, postID int64, body string, attachmentIDs []int64) (*Comment, error) {
	if err := requireUser(u); err != nil {
		return nil, err
	}
	var err error
	if body, err = validateCommentBody(body); err != nil {
		return nil, err
	}
	attachmentIDs = dedupeIDs(attachmentIDs)
	if len(attachmentIDs) > maxCommentAttachments {
		return nil, invalid("too_many_images", fmt.Sprintf("You can attach up to %d images per comment.", maxCommentAttachments))
	}
	var (
		c    store.CommentRow
		meta store.PostMeta
		atts []Attachment
	)
	if err := s.store.Tx(ctx, func(q *store.Queries) error {
		if meta, err = loadPostMeta(ctx, q, postID); err != nil {
			return err
		}
		if meta.MergedIntoID.Valid && !u.Admin() {
			return ErrPostMerged
		}
		if StatusKind(meta.Status).Closed() && !u.Admin() {
			return ErrPostClosed
		}
		if c, err = q.CreateComment(ctx, postID, u.ID, body); err != nil {
			return err
		}
		for _, aid := range attachmentIDs {
			n, err := q.AttachToComment(ctx, c.ID, aid, u.ID)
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
		return q.AddCommentCount(ctx, 1, postID)
	}); err != nil {
		return nil, err
	}
	comment := &Comment{
		ID: c.ID, PostID: c.PostID, Body: c.Body, CreatedAt: unix(c.CreatedAt),
		Author: Author{ID: u.ID, Name: displayName(u.Name), IsAdmin: u.IsAdmin}, Attachments: atts,
	}
	sideCtx, cancel := detach(ctx)
	defer cancel()
	s.createCommentNotifications(sideCtx, u, meta.ID, comment.ID)
	s.notifyNewComment(sideCtx, u, meta, comment)
	return comment, nil
}

func (s *Service) notifyNewComment(ctx context.Context, commenter *User, meta store.PostMeta, c *Comment) {
	postURL, site := fmt.Sprintf("%s/p/%d-%s", s.opts.BaseURL, meta.ID, Slug(meta.Title)), s.SiteNameCtx(ctx)
	sent := map[int64]bool{commenter.ID: true}
	var msgs []mailer.Message
	add := func(userID int64, email, userLang string) {
		if sent[userID] {
			return
		}
		sent[userID] = true
		sub, body := newCommentEmail(parseLang(userLang), site, c.Author.Name, commenter.Admin(), meta.Title, c.Body, postURL, s.UnsubscribeURL(userID))
		msgs = append(msgs, mailer.Message{To: email, Subject: sub, Body: body})
	}
	if commenter.Admin() {
		if subs, err := s.store.ListCommentSubscribers(ctx, meta.ID); err != nil {
			s.log.Error("list comment subscribers", "post", meta.ID, "err", err)
		} else {
			for _, sub := range subs {
				add(sub.ID, sub.Email, sub.Lang)
			}
		}
	} else {
		if author, err := s.store.GetUserByID(ctx, meta.AuthorID); err == nil && author.NotifyStatus != 0 {
			add(author.ID, author.Email, author.Lang)
		}
		if s.notifyAdminsEnabled(ctx) {
			if admins, err := s.store.ListAdmins(ctx); err == nil {
				for _, a := range admins {
					if a.NotifyStatus != 0 {
						add(a.ID, a.Email, a.Lang)
					}
				}
			}
		}
	}
	s.sendMailBatch(ctx, msgs)
	s.emitWebhook(ctx, "comment.created", postURL, fmt.Sprintf("[%s] New comment from %s on \"%s\"", site, c.Author.Name, meta.Title),
		&webhook.PostPayload{ID: meta.ID, Title: meta.Title, Status: meta.Status},
		&webhook.CommentPayload{ID: c.ID, Body: c.Body, Author: c.Author.Name})
}

func (s *Service) EditComment(ctx context.Context, u *User, id int64, body string) (*Comment, error) {
	if err := requireUser(u); err != nil {
		return nil, err
	}
	var err error
	if body, err = validateCommentBody(body); err != nil {
		return nil, err
	}
	now := s.Now()
	var (
		c    store.CommentRow
		atts []store.Attachment
	)
	if err := s.store.Tx(ctx, func(q *store.Queries) error {
		if c, err = q.GetComment(ctx, id); isNoRows(err) {
			return ErrCommentGone
		} else if err != nil {
			return err
		}
		if c.AuthorID != u.ID {
			return ErrForbidden
		}
		if now.Sub(unix(c.CreatedAt)) > CommentEditWindow {
			return ErrCommentEditClosed
		}
		meta, err := q.GetPostMeta(ctx, c.PostID)
		if err != nil {
			return err
		}
		if (meta.MergedIntoID.Valid || StatusKind(meta.Status).Closed()) && !u.Admin() {
			return ErrPostClosed
		}
		if err := q.EditComment(ctx, body, now.Unix(), id); err != nil {
			return err
		}
		atts, err = q.ListCommentAttachments(ctx, id)
		return err
	}); err != nil {
		return nil, err
	}
	editedAt := unix(now.Unix())
	return &Comment{
		ID: c.ID, PostID: c.PostID, Body: body, Author: Author{ID: u.ID, Name: displayName(u.Name), IsAdmin: u.IsAdmin},
		Attachments: toAttachments(atts), CreatedAt: unix(c.CreatedAt), EditedAt: &editedAt,
	}, nil
}

func (s *Service) DeleteComment(ctx context.Context, u *User, id int64) error {
	if err := requireUser(u); err != nil {
		return err
	}
	var files []string
	if err := s.store.Tx(ctx, func(q *store.Queries) error {
		c, err := q.GetComment(ctx, id)
		if isNoRows(err) {
			return ErrCommentGone
		} else if err != nil {
			return err
		}
		if c.AuthorID != u.ID && !u.Admin() {
			return ErrForbidden
		}
		if files, err = q.ListAttachmentFilenamesByComment(ctx, id); err != nil {
			return err
		}
		if err := q.DeleteCommentNotifications(ctx, id); err != nil {
			return err
		}
		if err := q.DeleteComment(ctx, id); err != nil {
			return err
		}
		return q.AddCommentCount(ctx, -1, c.PostID)
	}); err != nil {
		return err
	}
	s.removeFiles(files)
	return nil
}

type FollowResult struct {
	Following bool `json:"following"`
}

type Notification struct {
	ID            int64      `json:"id"`
	Kind          string     `json:"kind"`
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

func (s *Service) ToggleFollow(ctx context.Context, u *User, postID int64) (*FollowResult, error) {
	if err := requireUser(u); err != nil {
		return nil, err
	}
	following := false
	if err := s.store.Tx(ctx, func(q *store.Queries) error {
		meta, err := loadPostMeta(ctx, q, postID)
		if err != nil {
			return err
		}
		if meta.MergedIntoID.Valid {
			return ErrPostMerged
		}
		if removed, err := q.DeletePostFollow(ctx, postID, u.ID); err != nil {
			return err
		} else if removed > 0 {
			return nil
		}
		following = true
		return q.InsertPostFollow(ctx, postID, u.ID)
	}); err != nil {
		return nil, err
	}
	return &FollowResult{Following: following}, nil
}

func (s *Service) Notifications(ctx context.Context, u *User, before int64) (*NotificationPage, error) {
	if err := requireUser(u); err != nil {
		return nil, err
	}
	rows, err := s.store.ListNotifications(ctx, u.ID, before, notifPageSize+1)
	if err != nil {
		return nil, err
	}
	page := &NotificationPage{}
	if len(rows) > notifPageSize {
		rows = rows[:notifPageSize]
		page.Next = strconv.FormatInt(rows[len(rows)-1].ID, 10)
	}
	unread, err := s.store.CountUnreadNotifications(ctx, u.ID)
	if err != nil {
		return nil, err
	}
	out := make([]Notification, len(rows))
	for i, r := range rows {
		out[i] = Notification{
			ID: r.ID, Kind: r.Kind, Status: Status(r.Status), StatusName: r.StatusName, StatusKind: StatusKind(r.StatusKind),
			PostID: r.PostID, PostSlug: Slug(r.PostTitle), PostTitle: r.PostTitle,
			CommentID: r.CommentID.Int64, CommentBody: r.CommentBody, CommentAuthor: r.CommentAuthor,
			Read: r.ReadAt.Valid, CreatedAt: unix(r.CreatedAt),
		}
	}
	page.Notifications, page.Unread = out, unread
	return page, nil
}

func (s *Service) MarkNotificationsRead(ctx context.Context, u *User) error {
	if err := requireUser(u); err != nil {
		return err
	}
	return s.store.MarkNotificationsRead(ctx, u.ID)
}

func (s *Service) createPostNotifications(ctx context.Context, actor *User, postID int64, status string) {
	s.createNotifList(ctx, actor.ID, postID, sql.NullInt64{}, "status", status,
		s.store.CreateStatusNotificationsBatch(ctx, actor.ID, postID, status), s.store.ListStatusNotificationUserIDs)
}

func (s *Service) createCommentNotifications(ctx context.Context, actor *User, postID, commentID int64) {
	s.createNotifList(ctx, actor.ID, postID, nullInt(commentID), "comment", "",
		s.store.CreateCommentNotificationsBatch(ctx, actor.ID, postID, commentID), s.store.ListCommentNotificationUserIDs)
}

func (s *Service) createNotifList(ctx context.Context, actorID, postID int64, commentID sql.NullInt64, kind, status string,
	batchErr error, listFn func(context.Context, int64) ([]int64, error)) {
	if batchErr == nil {
		return
	}
	ids, err := listFn(ctx, postID)
	if err != nil {
		s.log.Error("list notification users", "kind", kind, "post", postID, "err", err)
		return
	}
	for _, id := range ids {
		if id != actorID {
			if err := s.store.CreateNotification(ctx, id, postID, commentID, kind, status); err != nil {
				s.log.Error("create notification", "kind", kind, "post", postID, "user", id, "err", err)
			}
		}
	}
}
