package service

import (
	"context"
	"database/sql"
	"encoding/csv"
	"errors"
	"fmt"
	"hash/fnv"
	"io"
	"math"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"wada-feedback/internal/store"
)

const (
	maxImportIdeas, maxImportComments, maxImportErrors            = 2000, 5000, 20
	maxImportTitleLen, maxImportBodyLen, maxImportResponseLen     = 200, 20000, 5000
	maxImportVotes                                                = 1_000_000_000
	importedUserName, importedUserEmail                           = "Imported feedback", "imported@import.invalid"
)

type ImportInput struct {
	Ideas    string `json:"ideas"`
	Comments string `json:"comments"`
}

type ImportReport struct {
	Ideas             int            `json:"ideas"`
	Comments          int            `json:"comments"`
	Skipped           int            `json:"skipped"`
	StatusCounts      map[string]int `json:"statusCounts"`
	UnknownStatuses   map[string]int `json:"unknownStatuses,omitempty"`
	NewCategories     []string       `json:"newCategories,omitempty"`
	Warnings          []string       `json:"warnings,omitempty"`
	Errors            []string       `json:"errors,omitempty"`
	CategoriesCreated int            `json:"categoriesCreated,omitempty"`
	UsersCreated      int            `json:"usersCreated,omitempty"`
}

type importIdea struct {
	line                                                int
	title, body, status, category                       string
	votes                                               int64
	authorEmail, authorName, response                   string
	createdAt                                           time.Time
}

type importComment struct {
	line                                     int
	postTitle, body, authorEmail, authorName string
	createdAt                                time.Time
}

type importPlan struct {
	ideas            []importIdea
	comments         []importComment
	skipped          int
	errors, warnings []string
}

func (p *importPlan) skip(file string, line int, msg string) {
	p.skipped++
	if len(p.errors) < maxImportErrors {
		p.errors = append(p.errors, fmt.Sprintf("%s row %d: %s", file, line, msg))
	}
}

func (p *importPlan) warn(file string, line int, msg string) {
	if len(p.warnings) < maxImportErrors {
		p.warnings = append(p.warnings, fmt.Sprintf("%s row %d: %s", file, line, msg))
	}
}

var importIdeaAliases = map[string]string{
	"title": "title", "idea": "title", "summary": "title", "post_title": "title",
	"body": "body", "description": "body", "details": "body", "content": "body", "text": "body", "post_detail": "body", "post_content": "body",
	"status": "status", "state": "status", "post_status": "status",
	"category": "category", "topic": "category", "board": "category", "segment": "category", "board_name": "category",
	"votes": "votes", "vote_count": "votes", "upvotes": "votes", "score": "votes", "upvote_count": "votes", "score_total_votes": "votes",
	"author_email": "author_email", "email": "author_email", "user_email": "author_email", "creator_email": "author_email", "author_s_email": "author_email",
	"author_name": "author_name", "author": "author_name", "user": "author_name", "user_name": "author_name", "creator": "author_name", "post_author": "author_name",
	"response": "response", "official_response": "response", "admin_response": "response", "answer": "response",
	"created_at": "created_at", "created": "created_at", "date": "created_at", "submitted_at": "created_at", "createdat": "created_at", "date_created": "created_at", "creation_date": "created_at",
}

var importCommentAliases = map[string]string{
	"post_title": "post_title", "idea_title": "post_title", "post": "post_title", "idea": "post_title", "title": "post_title",
	"body": "body", "comment": "body", "text": "body", "content": "body", "message": "body",
	"author_email": "author_email", "email": "author_email", "user_email": "author_email", "author_s_email": "author_email",
	"author_name": "author_name", "author": "author_name", "user": "author_name", "user_name": "author_name", "name": "author_name",
	"created_at": "created_at", "created": "created_at", "date": "created_at", "createdat": "created_at", "date_created": "created_at", "creation_date": "created_at",
}

var importStatusAliases = map[string]StatusKind{
	"open": KindOpen, "new": KindOpen, "under review": KindOpen, "review": KindOpen, "triaged": KindOpen, "triage": KindOpen, "backlog": KindOpen, "considering": KindOpen, "idea": KindOpen,
	"planned": KindPlanned, "next up": KindPlanned, "on the roadmap": KindPlanned, "roadmap": KindPlanned, "in planning": KindPlanned, "planning": KindPlanned,
	"in progress": KindInProgress, "in development": KindInProgress, "building": KindInProgress, "started": KindInProgress, "doing": KindInProgress,
	"done": KindDone, "complete": KindDone, "completed": KindDone, "shipped": KindDone, "released": KindDone, "live": KindDone, "closed": KindDone, "resolved": KindDone,
	"declined": KindDeclined, "won't do": KindDeclined, "wont do": KindDeclined, "won't fix": KindDeclined, "wont fix": KindDeclined, "not planned": KindDeclined, "rejected": KindDeclined, "out of scope": KindDeclined,
}

var importHeaderCleaner = regexp.MustCompile("[^a-z0-9]+")
var errImportTooManyRows = errors.New("too many rows")

type importRow struct {
	number int
	cells  []string
}

func readImportCSV(text string, aliases map[string]string, maxRows int) (map[string]int, []importRow, []string, error) {
	if !utf8.ValidString(text) {
		return nil, nil, nil, errors.New("the file is not UTF-8; export it as a UTF-8 CSV")
	}
	r := csv.NewReader(strings.NewReader(text))
	r.FieldsPerRecord, r.LazyQuotes, r.TrimLeadingSpace = -1, true, true
	headerRow, err := r.Read()
	if err == io.EOF {
		return nil, nil, nil, errors.New("file is empty")
	}
	if err != nil {
		return nil, nil, nil, err
	}
	header, seenDup := map[string]int{}, map[string]bool{}
	var duplicates []string
	for i, cell := range headerRow {
		k := strings.Trim(importHeaderCleaner.ReplaceAllString(strings.ToLower(strings.TrimPrefix(strings.TrimSpace(cell), "\ufeff")), "_"), "_")
		if canonical, ok := aliases[k]; ok {
			if _, exists := header[canonical]; exists {
				if !seenDup[canonical] {
					duplicates, seenDup[canonical] = append(duplicates, canonical), true
				}
			} else {
				header[canonical] = i
			}
		}
	}
	rows := make([]importRow, 0, 64)
	for {
		rec, err := r.Read()
		if err == io.EOF {
			return header, rows, duplicates, nil
		}
		if err != nil {
			return nil, nil, nil, err
		}
		empty := true
		for _, c := range rec {
			if strings.TrimSpace(c) != "" {
				empty = false
				break
			}
		}
		if empty {
			continue
		}
		if len(rows) >= maxRows {
			return nil, nil, nil, errImportTooManyRows
		}
		line, _ := r.FieldPos(0)
		rows = append(rows, importRow{number: line, cells: rec})
	}
}

func importCell(header map[string]int, cells []string, key string) string {
	if i, ok := header[key]; ok && i < len(cells) {
		return cells[i]
	}
	return ""
}

func truncateRunes(s string, n int) string {
	if runeLen(s) <= n {
		return s
	}
	return string([]rune(s)[:n])
}

var importTimeLayouts = []string{
	time.RFC3339, "2006-01-02 15:04:05", "2006-01-02T15:04:05", "2006-01-02",
	"1/2/2006", "1/2/06", "1/2/2006 15:04:05", "1/2/2006 3:04 PM", "2006/01/02", "2006/01/02 15:04:05",
	"Jan 2, 2006", "January 2, 2006", "Jan 2, 2006 15:04", "Jan 2, 2006 3:04 PM",
}

func parseImportTime(raw string) (time.Time, bool) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return time.Time{}, true
	}
	for _, layout := range importTimeLayouts {
		if t, err := time.Parse(layout, raw); err == nil {
			return t.UTC(), true
		}
	}
	if n, err := strconv.ParseInt(raw, 10, 64); err == nil {
		if n >= 1_000_000_000 {
			for n >= 100_000_000_000 {
				n /= 1_000
			}
			return time.Unix(n, 0).UTC(), true
		}
		if len(raw) == 8 && n >= 19_000_101 && n <= 21_001_231 {
			if t, err := time.Parse("20060102", raw); err == nil {
				return t.UTC(), true
			}
		}
	}
	if f, err := strconv.ParseFloat(raw, 64); err == nil && f >= 1 && f <= 100000 {
		days := int(f)
		return time.Date(1899, 12, 30, 0, 0, 0, 0, time.UTC).AddDate(0, 0, days).
			Add(time.Duration((f - float64(days)) * 24 * float64(time.Hour))).UTC(), true
	}
	return time.Time{}, false
}

func parseImportVotes(raw string) (int64, bool) {
	raw = strings.ReplaceAll(strings.TrimSpace(raw), ",", "")
	if raw == "" {
		return 0, true
	}
	n, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || n < 0 {
		return 0, false
	}
	if n > maxImportVotes {
		return maxImportVotes, false
	}
	return n, true
}

func parseImportAuthor(email, name string) (string, string, bool) {
	email, ok := strings.TrimSpace(email), true
	if email != "" {
		if norm, err := normalizeEmail(email); err == nil {
			email = norm
		} else {
			email, ok = "", false
		}
	}
	return email, truncateRunes(cleanLine(name), maxNameLen), ok
}

func openImportSection(plan *importPlan, kind, text string, aliases map[string]string, maxRows int, required ...string) (map[string]int, []importRow, error) {
	header, rows, duplicates, err := readImportCSV(text, aliases, maxRows)
	if errors.Is(err, errImportTooManyRows) {
		return nil, nil, invalid("import_too_large", fmt.Sprintf("Import at most %d %s at a time.", maxRows, kind))
	}
	if err != nil {
		return nil, nil, invalid("invalid_import", fmt.Sprintf("The %s CSV could not be read: %s", kind, err.Error()))
	}
	for _, name := range duplicates {
		plan.warn(kind, 1, fmt.Sprintf("duplicate %s column ignored", name))
	}
	for _, col := range required {
		if _, ok := header[col]; !ok {
			return nil, nil, invalid("invalid_import", fmt.Sprintf("The %s CSV needs a %s column.", kind, col))
		}
	}
	return header, rows, nil
}

func parseImport(input ImportInput, now time.Time) (*importPlan, error) {
	plan := &importPlan{}
	if strings.TrimSpace(input.Ideas) == "" {
		return nil, invalid("invalid_import", "Choose an ideas CSV file first.")
	}
	header, rows, err := openImportSection(plan, "ideas", input.Ideas, importIdeaAliases, maxImportIdeas, "title")
	if err != nil {
		return nil, err
	}
	for _, row := range rows {
		c, line := row.cells, row.number
		title, body, resp := cleanLine(importCell(header, c, "title")), cleanText(importCell(header, c, "body")), cleanText(importCell(header, c, "response"))
		switch {
		case title == "":
			plan.skip("ideas", line, "title is required")
			continue
		case runeLen(title) > maxImportTitleLen:
			plan.skip("ideas", line, fmt.Sprintf("title is longer than %d characters", maxImportTitleLen))
			continue
		case runeLen(body) > maxImportBodyLen:
			plan.skip("ideas", line, fmt.Sprintf("description is longer than %d characters", maxImportBodyLen))
			continue
		case runeLen(resp) > maxImportResponseLen:
			plan.skip("ideas", line, fmt.Sprintf("response is longer than %d characters", maxImportResponseLen))
			continue
		}
		email, name, emailOK := parseImportAuthor(importCell(header, c, "author_email"), importCell(header, c, "author_name"))
		if !emailOK {
			plan.warn("ideas", line, "author email is not valid; the idea will be imported without linking that address")
		}
		rawVotes := importCell(header, c, "votes")
		votes, votesOK := parseImportVotes(rawVotes)
		if !votesOK && strings.TrimSpace(rawVotes) != "" {
			plan.warn("ideas", line, fmt.Sprintf("vote count is invalid or out of range; using %d", votes))
		}
		rawDate := importCell(header, c, "created_at")
		createdAt, ok := parseImportTime(rawDate)
		if !ok && strings.TrimSpace(rawDate) != "" {
			plan.warn("ideas", line, fmt.Sprintf("date %q not recognized; using the import time", strings.TrimSpace(rawDate)))
		}
		cat := cleanLine(importCell(header, c, "category"))
		if runeLen(cat) > maxCategoryNameLen {
			plan.warn("ideas", line, fmt.Sprintf("category is longer than %d characters; it will be truncated", maxCategoryNameLen))
		}
		plan.ideas = append(plan.ideas, importIdea{
			line: line, title: title, body: body, response: resp, votes: votes, authorEmail: email, authorName: name, createdAt: createdAt,
			status: truncateRunes(cleanLine(importCell(header, c, "status")), 80), category: truncateRunes(cat, maxCategoryNameLen),
		})
	}
	for i := range plan.ideas {
		if plan.ideas[i].createdAt.IsZero() {
			plan.ideas[i].createdAt = now.Add(-time.Duration(len(plan.ideas)-i) * time.Minute)
		}
		if plan.ideas[i].createdAt.After(now) {
			plan.ideas[i].createdAt = now
		}
	}
	if strings.TrimSpace(input.Comments) != "" {
		header, rows, err = openImportSection(plan, "comments", input.Comments, importCommentAliases, maxImportComments, "post_title", "body")
		if err != nil {
			return nil, err
		}
		for _, row := range rows {
			c, line := row.cells, row.number
			postTitle, body := cleanLine(importCell(header, c, "post_title")), cleanText(importCell(header, c, "body"))
			switch {
			case postTitle == "":
				plan.skip("comments", line, "post_title is required")
				continue
			case runeLen(postTitle) > maxImportTitleLen:
				plan.skip("comments", line, fmt.Sprintf("post_title is longer than %d characters", maxImportTitleLen))
				continue
			case body == "":
				plan.skip("comments", line, "comment body is required")
				continue
			case runeLen(body) > maxCommentLen:
				plan.skip("comments", line, fmt.Sprintf("comment is longer than %d characters", maxCommentLen))
				continue
			}
			email, name, emailOK := parseImportAuthor(importCell(header, c, "author_email"), importCell(header, c, "author_name"))
			if !emailOK {
				plan.warn("comments", line, "author email is not valid; the comment will be imported without linking that address")
			}
			rawDate := importCell(header, c, "created_at")
			at, ok := parseImportTime(rawDate)
			if !ok && strings.TrimSpace(rawDate) != "" {
				plan.warn("comments", line, fmt.Sprintf("date %q not recognized; using the idea date", strings.TrimSpace(rawDate)))
			}
			if at.After(now) {
				at = now
			}
			plan.comments = append(plan.comments, importComment{line: line, postTitle: postTitle, body: body, authorEmail: email, authorName: name, createdAt: at})
		}
	}
	return plan, nil
}

func importTitleKey(title string) string { return strings.ToLower(strings.Join(strings.Fields(title), " ")) }

func (p *importPlan) commentMatches() ([]bool, []string) {
	counts := map[string]int{}
	for _, idea := range p.ideas {
		counts[importTitleKey(idea.title)]++
	}
	matches := make([]bool, len(p.comments))
	var errs []string
	for i, c := range p.comments {
		switch counts[importTitleKey(c.postTitle)] {
		case 1:
			matches[i] = true
		case 0:
			errs = append(errs, fmt.Sprintf("comments row %d: no imported idea titled %q", c.line, c.postTitle))
		default:
			errs = append(errs, fmt.Sprintf("comments row %d: more than one imported idea is titled %q", c.line, c.postTitle))
		}
	}
	return matches, errs
}

type importResolver struct {
	q                 *store.Queries
	create            bool
	statusBySlug      map[string]store.Status
	statusByName      map[string]store.Status
	kindFirst         map[string]store.Status
	defaultStatus     store.Status
	categoryByName    map[string]store.Category
	categoryBySlug    map[string]store.Category
	categoryPos       int64
	newCategories     []string
	newCategorySet    map[string]bool
	usedCategorySlugs map[string]bool
	userCache         map[string]store.User
	categoriesCreated int
	usersCreated      int
}

func newImportResolver(ctx context.Context, q *store.Queries, create bool) (*importResolver, error) {
	rows, err := q.ListStatuses(ctx)
	if err != nil {
		return nil, err
	}
	r := &importResolver{
		q: q, create: create, statusBySlug: map[string]store.Status{}, statusByName: map[string]store.Status{}, kindFirst: map[string]store.Status{},
		categoryByName: map[string]store.Category{}, categoryBySlug: map[string]store.Category{},
		newCategorySet: map[string]bool{}, usedCategorySlugs: map[string]bool{}, userCache: map[string]store.User{},
	}
	for _, s := range rows {
		r.statusBySlug[strings.ToLower(s.Slug)] = s
		if s.Name != "" {
			r.statusByName[strings.ToLower(s.Name)] = s
		}
		if _, ok := r.kindFirst[s.Kind]; !ok {
			r.kindFirst[s.Kind] = s
		}
	}
	open, ok := r.kindFirst[string(KindOpen)]
	if !ok {
		return nil, invalid("invalid_status", "No open status is configured.")
	}
	r.defaultStatus = open
	cats, err := q.ListCategories(ctx)
	if err != nil {
		return nil, err
	}
	r.categoryPos = int64(len(cats))
	for _, c := range cats {
		r.categoryByName[strings.ToLower(c.Name)] = c
		r.categoryBySlug[strings.ToLower(c.Slug)] = c
		r.usedCategorySlugs[strings.ToLower(c.Slug)] = true
	}
	return r, nil
}

func (r *importResolver) resolveStatus(raw string, rep *ImportReport) store.Status {
	raw = cleanLine(raw)
	if raw == "" {
		rep.StatusCounts[r.defaultStatus.Slug]++
		return r.defaultStatus
	}
	key := strings.ToLower(raw)
	for _, m := range []map[string]store.Status{r.statusBySlug, r.statusByName, r.kindFirst} {
		if s, ok := m[key]; ok {
			rep.StatusCounts[s.Slug]++
			return s
		}
	}
	if kind, ok := importStatusAliases[key]; ok {
		if s, ok := r.kindFirst[string(kind)]; ok {
			rep.StatusCounts[s.Slug]++
			return s
		}
	}
	rep.StatusCounts[r.defaultStatus.Slug]++
	if rep.UnknownStatuses == nil {
		rep.UnknownStatuses = map[string]int{}
	}
	rep.UnknownStatuses[raw]++
	return r.defaultStatus
}

func (r *importResolver) category(ctx context.Context, raw string) (sql.NullInt64, error) {
	name := truncateRunes(cleanLine(raw), maxCategoryNameLen)
	if name == "" {
		return sql.NullInt64{}, nil
	}
	key := strings.ToLower(name)
	if c, ok := r.categoryByName[key]; ok {
		return nullInt(c.ID), nil
	}
	if c, ok := r.categoryBySlug[key]; ok {
		r.categoryByName[key] = c
		return nullInt(c.ID), nil
	}
	if !r.create {
		if !r.newCategorySet[key] {
			r.newCategorySet[key] = true
			r.newCategories = append(r.newCategories, name)
		}
		return sql.NullInt64{}, nil
	}
	slug, _ := uniqueSlug(Slug(name), "category", func(s string) (bool, error) { return r.usedCategorySlugs[s], nil })
	created, err := r.q.CreateCategory(ctx, slug, name, r.categoryPos)
	if err != nil {
		return sql.NullInt64{}, err
	}
	r.categoryPos, r.categoriesCreated = r.categoryPos+1, r.categoriesCreated+1
	r.categoryByName[key], r.usedCategorySlugs[slug] = created, true
	return nullInt(created.ID), nil
}

func (r *importResolver) author(ctx context.Context, email, name string) (int64, error) {
	if email == "" && name == "" {
		email, name = importedUserEmail, importedUserName
	} else if email == "" {
		h := fnv.New32a()
		_, _ = h.Write([]byte(strings.ToLower(name)))
		base := Slug(name)
		if base == "" {
			base = "author"
		}
		email = fmt.Sprintf("import-%s-%08x@import.invalid", base, h.Sum32())
	} else {
		email = strings.ToLower(email)
	}
	u, ok := r.userCache[email]
	if !ok {
		var err error
		if u, err = r.q.GetUserByEmail(ctx, email); isNoRows(err) {
			if u, err = r.q.CreateUser(ctx, email, "member", string(langEN)); err != nil {
				return 0, err
			}
			r.usersCreated++
		} else if err != nil {
			return 0, err
		}
	}
	if name != "" && u.Name == "" {
		var err error
		if u, err = r.q.UpdateUserName(ctx, name, u.ID); err != nil {
			return 0, err
		}
	}
	r.userCache[email] = u
	return u.ID, nil
}

func initImportReport(plan *importPlan) (*ImportReport, []bool) {
	matches, commentErrors := plan.commentMatches()
	rep := &ImportReport{
		Skipped: plan.skipped, StatusCounts: map[string]int{},
		Warnings: append([]string{}, plan.warnings...), Errors: append([]string{}, plan.errors...),
	}
	for _, e := range commentErrors {
		if len(rep.Errors) >= maxImportErrors {
			break
		}
		rep.Errors = append(rep.Errors, e)
	}
	for _, ok := range matches {
		if !ok {
			rep.Skipped++
		}
	}
	return rep, matches
}

func (s *Service) PreviewImport(ctx context.Context, admin *User, in ImportInput) (*ImportReport, error) {
	if err := requireAdmin(admin); err != nil {
		return nil, err
	}
	plan, err := parseImport(in, s.Now())
	if err != nil {
		return nil, err
	}
	r, err := newImportResolver(ctx, s.store.Queries, false)
	if err != nil {
		return nil, err
	}
	rep, matches := initImportReport(plan)
	rep.Ideas = len(plan.ideas)
	for _, idea := range plan.ideas {
		r.resolveStatus(idea.status, rep)
		if _, err := r.category(ctx, idea.category); err != nil {
			return nil, err
		}
	}
	for _, ok := range matches {
		if ok {
			rep.Comments++
		}
	}
	rep.NewCategories = r.newCategories
	return rep, nil
}

func (s *Service) Import(ctx context.Context, admin *User, in ImportInput) (*ImportReport, error) {
	if err := requireAdmin(admin); err != nil {
		return nil, err
	}
	now := s.Now()
	plan, err := parseImport(in, now)
	if err != nil {
		return nil, err
	}
	rep, matches := initImportReport(plan)
	if err := s.store.Tx(ctx, func(q *store.Queries) error {
		r, err := newImportResolver(ctx, q, true)
		if err != nil {
			return err
		}
		ids, postTimes := map[string]int64{}, map[string]time.Time{}
		for _, idea := range plan.ideas {
			status := r.resolveStatus(idea.status, rep)
			catID, err := r.category(ctx, idea.category)
			if err != nil {
				return err
			}
			authorID, err := r.author(ctx, idea.authorEmail, idea.authorName)
			if err != nil {
				return err
			}
			var responseBy sql.NullInt64
			if idea.response != "" {
				responseBy = nullInt(admin.ID)
			}
			id, err := q.ImportPost(ctx, authorID, catID, idea.title, idea.body, status.Kind, status.Slug,
				idea.response, responseBy, idea.votes, idea.createdAt.Unix(), idea.createdAt.Unix())
			if err != nil {
				return err
			}
			// The creation time is real; the imported status and response are
			// current state, not historical decisions.
			if err := q.InsertCreatedEvent(ctx, id, admin.ID, "", ""); err != nil {
				return err
			}
			key := importTitleKey(idea.title)
			ids[key], postTimes[key] = id, idea.createdAt
			rep.Ideas++
		}
		seq := 0
		for i, c := range plan.comments {
			if !matches[i] {
				continue
			}
			key := importTitleKey(c.postTitle)
			postID := ids[key]
			at := c.createdAt
			if at.IsZero() {
				if at = postTimes[key].Add(time.Duration(seq+1) * time.Second); at.After(now) {
					at = now
				}
			}
			seq++
			authorID, err := r.author(ctx, c.authorEmail, c.authorName)
			if err != nil {
				return err
			}
			if _, err := q.ImportComment(ctx, postID, authorID, c.body, at.Unix()); err != nil {
				return err
			}
			if err := q.AddCommentCount(ctx, 1, postID); err != nil {
				return err
			}
			rep.Comments++
		}
		rep.CategoriesCreated, rep.UsersCreated = r.categoriesCreated, r.usersCreated
		return nil
	}); err != nil {
		return nil, err
	}
	return rep, nil
}

func (s *Service) ExportCSV(ctx context.Context, admin *User, kind string, w io.Writer) error {
	if err := requireAdmin(admin); err != nil {
		return err
	}
	cw := csv.NewWriter(w)
	switch kind {
	case "ideas":
		rows, err := s.store.ExportIdeas(ctx)
		if err != nil {
			return err
		}
		if err := cw.Write([]string{"title", "body", "status", "category", "votes", "author_email", "author_name", "response", "created_at", "url"}); err != nil {
			return err
		}
		for _, r := range rows {
			u := s.opts.BaseURL + "/p/" + strconv.FormatInt(r.ID, 10) + "-" + Slug(r.Title)
			if err := cw.Write(safeCells(r.Title, r.Body, r.Status, r.Category, strconv.FormatInt(r.VoteCount, 10),
				r.AuthorEmail, r.AuthorName, r.Response, unix(r.CreatedAt).Format(time.RFC3339), u)); err != nil {
				return err
			}
		}
	case "comments":
		rows, err := s.store.ExportComments(ctx)
		if err != nil {
			return err
		}
		if err := cw.Write([]string{"post_title", "body", "author_email", "author_name", "created_at"}); err != nil {
			return err
		}
		for _, r := range rows {
			if err := cw.Write(safeCells(r.PostTitle, r.Body, r.AuthorEmail, r.AuthorName, unix(r.CreatedAt).Format(time.RFC3339))); err != nil {
				return err
			}
		}
	default:
		return invalid("invalid_export", "Export ideas or comments.")
	}
	cw.Flush()
	return cw.Error()
}

func safeCells(cells ...string) []string {
	for i, c := range cells {
		if c == "" || !strings.ContainsRune("=+-@\t\r", rune(c[0])) {
			continue
		}
		if c[0] == '-' {
			if f, err := strconv.ParseFloat(c, 64); err == nil && !math.IsNaN(f) && !math.IsInf(f, 0) {
				continue
			}
		}
		cells[i] = "'" + c
	}
	return cells
}
