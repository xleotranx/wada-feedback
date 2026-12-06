package service

import (
	"context"
	"database/sql"
	"encoding/csv"
	"errors"
	"fmt"
	"hash/fnv"
	"io"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"wada-feedback/internal/store/db"
)

const (
	maxImportIdeas       = 2000
	maxImportComments    = 5000
	maxImportErrors      = 20
	maxImportTitleLen    = 200
	maxImportBodyLen     = 20000
	maxImportResponseLen = 5000
	maxImportVotes       = 1_000_000_000 // keeps merged totals far from int64 overflow
)

const (
	importedUserName  = "Imported feedback"
	importedUserEmail = "imported@import.invalid"
)

type ImportInput struct {
	Ideas    string `json:"ideas"`
	Comments string `json:"comments"`
}

// ImportReport is both the preview and the result of an import.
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
	line        int
	title       string
	body        string
	status      string
	category    string
	votes       int64
	authorEmail string
	authorName  string
	response    string
	createdAt   time.Time
}

type importComment struct {
	line        int
	postTitle   string
	body        string
	authorEmail string
	authorName  string
	createdAt   time.Time
}

type importPlan struct {
	ideas    []importIdea
	comments []importComment
	skipped  int
	errors   []string
	warnings []string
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
	"title": "title", "idea": "title", "summary": "title",
	"body": "body", "description": "body", "details": "body", "content": "body", "text": "body",
	"status": "status", "state": "status",
	"category": "category", "topic": "category", "board": "category", "segment": "category",
	"votes": "votes", "vote_count": "votes", "upvotes": "votes", "score": "votes",
	"author_email": "author_email", "email": "author_email", "user_email": "author_email", "creator_email": "author_email",
	"author_name": "author_name", "author": "author_name", "user": "author_name", "user_name": "author_name", "creator": "author_name",
	"response": "response", "official_response": "response", "admin_response": "response", "answer": "response",
	"created_at": "created_at", "created": "created_at", "date": "created_at", "submitted_at": "created_at", "createdat": "created_at",
	"post_title": "title", "post_detail": "body", "post_content": "body",
	"upvote_count": "votes", "score_total_votes": "votes",
	"date_created": "created_at", "creation_date": "created_at",
	"post_status": "status", "post_author": "author_name",
	"board_name": "category", "author_s_email": "author_email",
}

var importCommentAliases = map[string]string{
	"post_title": "post_title", "idea_title": "post_title", "post": "post_title", "idea": "post_title", "title": "post_title",
	"body": "body", "comment": "body", "text": "body", "content": "body", "message": "body",
	"author_email": "author_email", "email": "author_email", "user_email": "author_email",
	"author_name": "author_name", "author": "author_name", "user": "author_name", "user_name": "author_name", "name": "author_name",
	"created_at": "created_at", "created": "created_at", "date": "created_at", "createdat": "created_at",
	"date_created": "created_at", "creation_date": "created_at",
	"author_s_email": "author_email",
}

var importStatusAliases = map[string]StatusKind{
	"open": KindOpen, "new": KindOpen, "under review": KindOpen, "review": KindOpen,
	"triaged": KindOpen, "triage": KindOpen, "backlog": KindOpen, "considering": KindOpen, "idea": KindOpen,
	"planned": KindPlanned, "next up": KindPlanned, "on the roadmap": KindPlanned,
	"roadmap": KindPlanned, "in planning": KindPlanned, "planning": KindPlanned,
	"in progress": KindInProgress, "in development": KindInProgress, "building": KindInProgress,
	"started": KindInProgress, "doing": KindInProgress,
	"done": KindDone, "complete": KindDone, "completed": KindDone, "shipped": KindDone,
	"released": KindDone, "live": KindDone, "closed": KindDone, "resolved": KindDone,
	"declined": KindDeclined, "won't do": KindDeclined, "wont do": KindDeclined,
	"won't fix": KindDeclined, "wont fix": KindDeclined, "not planned": KindDeclined,
	"rejected": KindDeclined, "out of scope": KindDeclined,
}

var importHeaderCleaner = regexp.MustCompile("[^a-z0-9]+")

// normalizeImportHeader handles the headers real exports use: "Post Title",
// "Score (Total Votes)", "Author's Email", "Date created", and so on.
func normalizeImportHeader(s string) string {
	s = strings.TrimPrefix(strings.TrimSpace(s), "\ufeff")
	s = strings.ToLower(s)
	return strings.Trim(importHeaderCleaner.ReplaceAllString(s, "_"), "_")
}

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
	r.FieldsPerRecord = -1
	r.LazyQuotes = true
	r.TrimLeadingSpace = true
	headerRow, err := r.Read()
	if err == io.EOF {
		return nil, nil, nil, fmt.Errorf("file is empty")
	}
	if err != nil {
		return nil, nil, nil, err
	}
	header := map[string]int{}
	var duplicates []string
	seenDuplicate := map[string]bool{}
	for i, cell := range headerRow {
		key := normalizeImportHeader(cell)
		if canonical, ok := aliases[key]; ok {
			if _, exists := header[canonical]; exists {
				if !seenDuplicate[canonical] {
					duplicates = append(duplicates, canonical)
					seenDuplicate[canonical] = true
				}
				continue
			}
			header[canonical] = i
		}
	}
	rows := make([]importRow, 0, 64)
	for {
		record, err := r.Read()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, nil, nil, err
		}
		if len(record) == 0 || importRowEmpty(record) {
			continue
		}
		if len(rows) >= maxRows {
			return nil, nil, nil, errImportTooManyRows
		}
		line, _ := r.FieldPos(0)
		rows = append(rows, importRow{number: line, cells: record})
	}
	return header, rows, duplicates, nil
}

func importCell(header map[string]int, cells []string, key string) string {
	i, ok := header[key]
	if !ok || i >= len(cells) {
		return ""
	}
	return cells[i]
}

func importRowEmpty(cells []string) bool {
	for _, c := range cells {
		if strings.TrimSpace(c) != "" {
			return false
		}
	}
	return true
}

func truncateRunes(s string, n int) string {
	if runeLen(s) <= n {
		return s
	}
	return string([]rune(s)[:n])
}

func parseImportTime(raw string) (time.Time, bool) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return time.Time{}, true
	}
	layouts := []string{
		time.RFC3339,
		"2006-01-02 15:04:05", "2006-01-02T15:04:05", "2006-01-02",
		"1/2/2006", "1/2/06", "1/2/2006 15:04:05", "1/2/2006 3:04 PM",
		"2006/01/02", "2006/01/02 15:04:05",
		"Jan 2, 2006", "January 2, 2006", "Jan 2, 2006 15:04", "Jan 2, 2006 3:04 PM",
	}
	for _, layout := range layouts {
		if t, err := time.Parse(layout, raw); err == nil {
			return t.UTC(), true
		}
	}
	if n, err := strconv.ParseInt(raw, 10, 64); err == nil {
		if n >= 1_000_000_000 {
			// Epoch exports show up in seconds, milliseconds, microseconds, or
			// nanoseconds; pick the unit by magnitude instead of clamping the
			// later ones to "now".
			switch {
			case n >= 100_000_000_000_000_000:
				n /= 1_000_000_000
			case n >= 100_000_000_000_000:
				n /= 1_000_000
			case n >= 100_000_000_000:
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
	// Excel stores dates as days since 1899-12-30.
	if f, err := strconv.ParseFloat(raw, 64); err == nil && f >= 1 && f <= 100000 {
		days := int(f)
		frac := f - float64(days)
		t := time.Date(1899, 12, 30, 0, 0, 0, 0, time.UTC).
			AddDate(0, 0, days).
			Add(time.Duration(frac * 24 * float64(time.Hour)))
		return t.UTC(), true
	}
	return time.Time{}, false
}

// parseImportVotes returns the count and whether the cell was usable. A
// clamped or invalid value is reported by the caller as a warning.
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

// parseImportAuthor drops an address it cannot verify instead of failing the
// row, but tells the caller so the preview can warn about the lost link.
func parseImportAuthor(email, name string) (string, string, bool) {
	email = strings.TrimSpace(email)
	valid := true
	if email != "" {
		if normalized, err := normalizeEmail(email); err == nil {
			email = normalized
		} else {
			email, valid = "", false
		}
	}
	name = truncateRunes(cleanLine(name), maxNameLen)
	return email, name, valid
}

func parseImport(input ImportInput, now time.Time) (*importPlan, error) {
	plan := &importPlan{}
	if strings.TrimSpace(input.Ideas) == "" {
		return nil, invalid("invalid_import", "Choose an ideas CSV file first.")
	}
	header, rows, duplicates, err := readImportCSV(input.Ideas, importIdeaAliases, maxImportIdeas)
	if errors.Is(err, errImportTooManyRows) {
		return nil, invalid("import_too_large", fmt.Sprintf("Import at most %d ideas at a time.", maxImportIdeas))
	}
	if err != nil {
		return nil, invalid("invalid_import", "The ideas CSV could not be read: "+err.Error())
	}
	for _, name := range duplicates {
		plan.warn("ideas", 1, fmt.Sprintf("duplicate %s column ignored", name))
	}
	if _, ok := header["title"]; !ok {
		return nil, invalid("invalid_import", "The ideas CSV needs a title column.")
	}
	for _, row := range rows {
		cells, line := row.cells, row.number
		title := cleanLine(importCell(header, cells, "title"))
		if title == "" {
			plan.skip("ideas", line, "title is required")
			continue
		}
		if runeLen(title) > maxImportTitleLen {
			plan.skip("ideas", line, fmt.Sprintf("title is longer than %d characters", maxImportTitleLen))
			continue
		}
		body := cleanText(importCell(header, cells, "body"))
		if runeLen(body) > maxImportBodyLen {
			plan.skip("ideas", line, fmt.Sprintf("description is longer than %d characters", maxImportBodyLen))
			continue
		}
		response := cleanText(importCell(header, cells, "response"))
		if runeLen(response) > maxImportResponseLen {
			plan.skip("ideas", line, fmt.Sprintf("response is longer than %d characters", maxImportResponseLen))
			continue
		}
		email, name, emailValid := parseImportAuthor(importCell(header, cells, "author_email"), importCell(header, cells, "author_name"))
		if !emailValid {
			plan.warn("ideas", line, "author email is not valid; the idea will be imported without linking that address")
		}
		rawVotes := importCell(header, cells, "votes")
		votes, votesValid := parseImportVotes(rawVotes)
		if !votesValid && strings.TrimSpace(rawVotes) != "" {
			plan.warn("ideas", line, fmt.Sprintf("vote count is invalid or out of range; using %d", votes))
		}
		rawDate := importCell(header, cells, "created_at")
		createdAt, ok := parseImportTime(rawDate)
		if !ok && strings.TrimSpace(rawDate) != "" {
			plan.warn("ideas", line, fmt.Sprintf("date %q not recognized; using the import time", strings.TrimSpace(rawDate)))
		}
		category := cleanLine(importCell(header, cells, "category"))
		if runeLen(category) > maxCategoryNameLen {
			plan.warn("ideas", line, fmt.Sprintf("category is longer than %d characters; it will be truncated", maxCategoryNameLen))
		}
		plan.ideas = append(plan.ideas, importIdea{
			line:        line,
			title:       title,
			body:        body,
			status:      truncateRunes(cleanLine(importCell(header, cells, "status")), 80),
			category:    truncateRunes(category, maxCategoryNameLen),
			votes:       votes,
			authorEmail: email,
			authorName:  name,
			response:    response,
			createdAt:   createdAt,
		})
	}
	if len(plan.ideas) > maxImportIdeas {
		return nil, invalid("import_too_large", fmt.Sprintf("Import at most %d ideas at a time.", maxImportIdeas))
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
		header, rows, duplicates, err = readImportCSV(input.Comments, importCommentAliases, maxImportComments)
		if errors.Is(err, errImportTooManyRows) {
			return nil, invalid("import_too_large", fmt.Sprintf("Import at most %d comments at a time.", maxImportComments))
		}
		if err != nil {
			return nil, invalid("invalid_import", "The comments CSV could not be read: "+err.Error())
		}
		for _, name := range duplicates {
			plan.warn("comments", 1, fmt.Sprintf("duplicate %s column ignored", name))
		}
		if _, ok := header["post_title"]; !ok {
			return nil, invalid("invalid_import", "The comments CSV needs a post_title column.")
		}
		if _, ok := header["body"]; !ok {
			return nil, invalid("invalid_import", "The comments CSV needs a body column.")
		}
		for _, row := range rows {
			cells, line := row.cells, row.number
			postTitle := cleanLine(importCell(header, cells, "post_title"))
			body := cleanText(importCell(header, cells, "body"))
			if postTitle == "" {
				plan.skip("comments", line, "post_title is required")
				continue
			}
			if runeLen(postTitle) > maxImportTitleLen {
				plan.skip("comments", line, fmt.Sprintf("post_title is longer than %d characters", maxImportTitleLen))
				continue
			}
			if body == "" {
				plan.skip("comments", line, "comment body is required")
				continue
			}
			if runeLen(body) > maxCommentLen {
				plan.skip("comments", line, fmt.Sprintf("comment is longer than %d characters", maxCommentLen))
				continue
			}
			email, name, emailValid := parseImportAuthor(importCell(header, cells, "author_email"), importCell(header, cells, "author_name"))
			if !emailValid {
				plan.warn("comments", line, "author email is not valid; the comment will be imported without linking that address")
			}
			rawDate := importCell(header, cells, "created_at")
			at, ok := parseImportTime(rawDate)
			if !ok && strings.TrimSpace(rawDate) != "" {
				plan.warn("comments", line, fmt.Sprintf("date %q not recognized; using the idea date", strings.TrimSpace(rawDate)))
			}
			if at.After(now) {
				at = now
			}
			plan.comments = append(plan.comments, importComment{
				line: line, postTitle: postTitle, body: body,
				authorEmail: email, authorName: name, createdAt: at,
			})
		}
		if len(plan.comments) > maxImportComments {
			return nil, invalid("import_too_large", fmt.Sprintf("Import at most %d comments at a time.", maxImportComments))
		}
	}
	return plan, nil
}

func importTitleKey(title string) string {
	return strings.ToLower(strings.Join(strings.Fields(title), " "))
}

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

func appendImportErrors(dst *[]string, src []string) {
	for _, e := range src {
		if len(*dst) >= maxImportErrors {
			return
		}
		*dst = append(*dst, e)
	}
}

type importResolver struct {
	q        *db.Queries
	create   bool
	statuses []db.Status

	statusBySlug  map[string]db.Status
	statusByName  map[string]db.Status
	kindFirst     map[string]db.Status
	defaultStatus db.Status

	categoryByName    map[string]db.Category
	categoryBySlug    map[string]db.Category
	categoryPos       int64
	newCategories     []string
	newCategorySet    map[string]bool
	usedCategorySlugs map[string]bool

	userCache         map[string]db.User
	categoriesCreated int
	usersCreated      int
}

func newImportResolver(ctx context.Context, q *db.Queries, create bool) (*importResolver, error) {
	rows, err := q.ListStatuses(ctx)
	if err != nil {
		return nil, err
	}
	r := &importResolver{
		q: q, create: create,
		statusBySlug: map[string]db.Status{}, statusByName: map[string]db.Status{}, kindFirst: map[string]db.Status{},
		categoryByName: map[string]db.Category{}, categoryBySlug: map[string]db.Category{},
		newCategorySet: map[string]bool{}, userCache: map[string]db.User{},
		usedCategorySlugs: map[string]bool{},
	}
	for _, row := range rows {
		s := db.Status{Slug: row.Slug, Name: row.Name, Kind: row.Kind, Position: row.Position}
		r.statuses = append(r.statuses, s)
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

func (r *importResolver) resolveStatus(raw string) (db.Status, bool) {
	raw = cleanLine(raw)
	if raw == "" {
		return r.defaultStatus, true
	}
	key := strings.ToLower(raw)
	if s, ok := r.statusBySlug[key]; ok {
		return s, true
	}
	if s, ok := r.statusByName[key]; ok {
		return s, true
	}
	if s, ok := r.kindFirst[key]; ok {
		return s, true
	}
	if kind, ok := importStatusAliases[key]; ok {
		if s, ok := r.kindFirst[string(kind)]; ok {
			return s, true
		}
	}
	return r.defaultStatus, false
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
	base := Slug(name)
	if base == "" {
		base = "category"
	}
	if c, ok := r.categoryBySlug[base]; ok {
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
	slug := base
	for suffix := 2; r.usedCategorySlugs[slug]; suffix++ {
		slug = base + "-" + strconv.Itoa(suffix)
	}
	created, err := r.q.CreateCategory(ctx, db.CreateCategoryParams{
		Slug: slug, Name: name, Position: r.categoryPos,
	})
	if err != nil {
		return sql.NullInt64{}, err
	}
	r.categoryPos++
	r.categoriesCreated++
	r.categoryByName[key] = created
	r.usedCategorySlugs[slug] = true
	// Do not index created categories by slug: a second new name that slugs to
	// the same base ("C" / "C++") must get its own suffixed slug, not silently
	// merge into the first. Preview never creates, so indexing here also made
	// preview and import disagree.
	return nullInt(created.ID), nil
}

func importAuthorEmail(email, name string) string {
	if email != "" {
		return email
	}
	if name == "" {
		return importedUserEmail
	}
	h := fnv.New32a()
	_, _ = h.Write([]byte(strings.ToLower(name)))
	base := Slug(name)
	if base == "" {
		base = "author"
	}
	return fmt.Sprintf("import-%s-%08x@import.invalid", base, h.Sum32())
}

func (r *importResolver) author(ctx context.Context, email, name string) (int64, error) {
	if email == "" && name == "" {
		email, name = importedUserEmail, importedUserName
	} else {
		email = strings.ToLower(importAuthorEmail(email, name))
	}
	if u, ok := r.userCache[email]; ok {
		if name != "" && u.Name == "" {
			u, err := r.q.UpdateUserName(ctx, db.UpdateUserNameParams{Name: name, ID: u.ID})
			if err != nil {
				return 0, err
			}
			r.userCache[email] = u
		}
		return u.ID, nil
	}
	u, err := r.q.GetUserByEmail(ctx, email)
	if err == nil {
		if name != "" && u.Name == "" {
			u, err = r.q.UpdateUserName(ctx, db.UpdateUserNameParams{Name: name, ID: u.ID})
			if err != nil {
				return 0, err
			}
		}
		r.userCache[email] = u
		return u.ID, nil
	}
	if !isNoRows(err) {
		return 0, err
	}
	u, err = r.q.CreateUser(ctx, db.CreateUserParams{Email: email, Role: "member", Lang: string(langEN)})
	if err != nil {
		return 0, err
	}
	if name != "" {
		u, err = r.q.UpdateUserName(ctx, db.UpdateUserNameParams{Name: name, ID: u.ID})
		if err != nil {
			return 0, err
		}
	}
	r.usersCreated++
	r.userCache[email] = u
	return u.ID, nil
}

// PreviewImport parses both files and reports what would happen, without writing.
func (s *Service) PreviewImport(ctx context.Context, admin *User, in ImportInput) (*ImportReport, error) {
	if !admin.Admin() {
		return nil, ErrForbidden
	}
	plan, err := parseImport(in, s.Now())
	if err != nil {
		return nil, err
	}
	r, err := newImportResolver(ctx, s.store.Queries, false)
	if err != nil {
		return nil, err
	}
	report := &ImportReport{
		Ideas:        len(plan.ideas),
		Skipped:      plan.skipped,
		StatusCounts: map[string]int{},
		Warnings:     append([]string{}, plan.warnings...),
		Errors:       append([]string{}, plan.errors...),
	}
	for _, idea := range plan.ideas {
		status, matched := r.resolveStatus(idea.status)
		report.StatusCounts[status.Slug]++
		if !matched {
			if report.UnknownStatuses == nil {
				report.UnknownStatuses = map[string]int{}
			}
			report.UnknownStatuses[idea.status]++
		}
		if _, err := r.category(ctx, idea.category); err != nil {
			return nil, err
		}
	}
	matches, commentErrors := plan.commentMatches()
	for _, ok := range matches {
		if ok {
			report.Comments++
		} else {
			report.Skipped++
		}
	}
	appendImportErrors(&report.Errors, commentErrors)
	report.NewCategories = r.newCategories
	return report, nil
}

// Import writes all valid ideas and comments in one transaction. No emails or
// webhooks are sent for imported rows.
func (s *Service) Import(ctx context.Context, admin *User, in ImportInput) (*ImportReport, error) {
	if !admin.Admin() {
		return nil, ErrForbidden
	}
	plan, err := parseImport(in, s.Now())
	if err != nil {
		return nil, err
	}
	now := s.Now()
	matches, commentErrors := plan.commentMatches()
	report := &ImportReport{
		Skipped:      plan.skipped,
		StatusCounts: map[string]int{},
		Warnings:     append([]string{}, plan.warnings...),
		Errors:       append([]string{}, plan.errors...),
	}
	appendImportErrors(&report.Errors, commentErrors)
	for _, ok := range matches {
		if !ok {
			report.Skipped++
		}
	}
	err = s.store.Tx(ctx, func(q *db.Queries) error {
		r, err := newImportResolver(ctx, q, true)
		if err != nil {
			return err
		}
		ids := map[string]int64{}
		ambiguous := map[string]bool{}
		postTimes := map[string]time.Time{}
		for _, idea := range plan.ideas {
			status, matched := r.resolveStatus(idea.status)
			report.StatusCounts[status.Slug]++
			if !matched {
				if report.UnknownStatuses == nil {
					report.UnknownStatuses = map[string]int{}
				}
				report.UnknownStatuses[idea.status]++
			}
			catID, err := r.category(ctx, idea.category)
			if err != nil {
				return err
			}
			authorID, err := r.author(ctx, idea.authorEmail, idea.authorName)
			if err != nil {
				return err
			}
			responseBy := sql.NullInt64{}
			if idea.response != "" {
				responseBy = nullInt(admin.ID)
			}
			id, err := q.ImportPost(ctx, db.ImportPostParams{
				AuthorID: authorID, CategoryID: catID,
				Title: idea.title, Body: idea.body,
				Status: string(status.Kind), StatusKey: nullString(status.Slug),
				Response: idea.response, ResponseBy: responseBy,
				VoteCount: idea.votes,
				CreatedAt: idea.createdAt.Unix(), UpdatedAt: idea.createdAt.Unix(),
			})
			if err != nil {
				return err
			}
			key := importTitleKey(idea.title)
			if _, exists := ids[key]; exists {
				ambiguous[key] = true
			} else {
				ids[key] = id
			}
			postTimes[key] = idea.createdAt
			report.Ideas++
		}
		commentSeq := 0
		for i, c := range plan.comments {
			if !matches[i] {
				continue
			}
			key := importTitleKey(c.postTitle)
			postID := ids[key]
			if postID == 0 || ambiguous[key] {
				continue
			}
			at := c.createdAt
			if at.IsZero() {
				at = postTimes[key].Add(time.Duration(commentSeq+1) * time.Second)
				if at.After(now) {
					at = now
				}
			}
			commentSeq++
			authorID, err := r.author(ctx, c.authorEmail, c.authorName)
			if err != nil {
				return err
			}
			if _, err := q.ImportComment(ctx, db.ImportCommentParams{
				PostID: postID, AuthorID: authorID, Body: c.body, CreatedAt: at.Unix(),
			}); err != nil {
				return err
			}
			if err := q.AddCommentCount(ctx, db.AddCommentCountParams{Delta: 1, ID: postID}); err != nil {
				return err
			}
			report.Comments++
		}
		report.CategoriesCreated = r.categoriesCreated
		report.UsersCreated = r.usersCreated
		return nil
	})
	if err != nil {
		return nil, err
	}
	return report, nil
}
