package store

import (
	"context"
	"database/sql"
	"strings"
)

type Queryer interface {
	ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error)
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}

type Queries struct{ q Queryer }

func exec(ctx context.Context, q Queryer, query string, args ...any) error {
	_, err := q.ExecContext(ctx, query, args...)
	return err
}

func execRows(ctx context.Context, q Queryer, query string, args ...any) (int64, error) {
	res, err := q.ExecContext(ctx, query, args...)
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}

func scalar[T any](ctx context.Context, q Queryer, query string, args ...any) (T, error) {
	var v T
	err := q.QueryRowContext(ctx, query, args...).Scan(&v)
	return v, err
}

func queryRow[T any](ctx context.Context, q Queryer, scan func(scannable) (T, error), query string, args ...any) (T, error) {
	return scan(q.QueryRowContext(ctx, query, args...))
}

func queryRows[T any](ctx context.Context, q Queryer, scan func(scannable) (T, error), query string, args ...any) ([]T, error) {
	rows, err := q.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []T{}
	for rows.Next() {
		v, err := scan(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, rows.Err()
}

// ---- domain rows ----

type User struct {
	ID, NotifyStatus, CreatedAt int64
	Email, Name, Role, Lang     string
}

type Category struct {
	ID, Position, CreatedAt int64
	Slug, Name              string
}

type Status struct {
	Slug, Name, Kind    string
	Position, PostCount int64
}

type PostDetail struct {
	ID, AuthorID, VoteCount, CommentCount, CreatedAt, UpdatedAt                int64
	CategoryID, ResponseBy, MergedIntoID, ChangelogPublishedAt                 sql.NullInt64
	Title, Body, Status, StatusKey, Response                                   string
	AuthorName, ResponseByName, CategorySlug, CategoryName, MergedIntoTitle    string
	StatusName                                                                 string
	Voted, IsFollowing                                                         bool
}

type PostMeta struct {
	ID, AuthorID, VoteCount, UpdatedAt                          int64
	Status, Title, Response                                     string
	StatusKey                                                   sql.NullString
	ResponseBy, CategoryID, MergedIntoID, ChangelogPublishedAt  sql.NullInt64
}

type CommentRow struct {
	ID, PostID, AuthorID, CreatedAt int64
	Body, AuthorName, AuthorRole    string
	EditedAt                        sql.NullInt64
}

type Attachment struct {
	ID, UploaderID, SizeBytes, Width, Height, CreatedAt int64
	PostID, CommentID                                   sql.NullInt64
	Filename, OrigName, Mime                            string
}

type NotificationRow struct {
	ID, PostID, CreatedAt                                                  int64
	Kind, Status, PostTitle, CommentBody, CommentAuthor, StatusName        string
	StatusKind                                                             string
	CommentID, ReadAt                                                      sql.NullInt64
}

type APITokenRow struct {
	ID, UserID, CreatedAt        int64
	Name, Prefix, Scope, UserEmail string
	LastUsedAt                   sql.NullInt64
}

type Subscriber struct {
	ID          int64
	Email, Lang string
}

type PostEventRow struct {
	ID, PostID, CreatedAt                                  int64
	ActorID                                                sql.NullInt64
	Kind, FromStatus, FromKind, ToStatus, ToKind, ActorName string
}

type ExportIdeaRow struct {
	ID, VoteCount, CreatedAt                                             int64
	Title, Body, Status, Category, AuthorEmail, AuthorName, Response string
}

type ExportCommentRow struct {
	CreatedAt                               int64
	PostTitle, Body, AuthorEmail, AuthorName string
}

type SitemapRow struct {
	ID, UpdatedAt int64
	Title         string
}

// ---- scanners ----

type scannable interface{ Scan(...any) error }

func scanUser(r scannable) (User, error) {
	var u User
	return u, r.Scan(&u.ID, &u.Email, &u.Name, &u.Role, &u.NotifyStatus, &u.Lang, &u.CreatedAt)
}

func scanCategory(r scannable) (Category, error) {
	var c Category
	return c, r.Scan(&c.ID, &c.Slug, &c.Name, &c.Position, &c.CreatedAt)
}

func scanStatus(r scannable) (Status, error) {
	var s Status
	return s, r.Scan(&s.Slug, &s.Name, &s.Kind, &s.Position, &s.PostCount)
}

func scanAttachment(r scannable) (Attachment, error) {
	var a Attachment
	return a, r.Scan(&a.ID, &a.PostID, &a.CommentID, &a.UploaderID, &a.Filename, &a.OrigName, &a.Mime, &a.SizeBytes, &a.Width, &a.Height, &a.CreatedAt)
}

func scanSubscriber(r scannable) (Subscriber, error) {
	var s Subscriber
	return s, r.Scan(&s.ID, &s.Email, &s.Lang)
}

const (
	userCols = `id, email, name, role, notify_status, lang, created_at`
	attCols  = `id, post_id, comment_id, uploader_id, filename, orig_name, mime, size_bytes, width, height, created_at`
)

// ---- users & sessions ----

func (q *Queries) GetUserByEmail(ctx context.Context, email string) (User, error) {
	return queryRow(ctx, q.q, scanUser, `SELECT `+userCols+` FROM users WHERE email = ?`, email)
}
func (q *Queries) GetUserByID(ctx context.Context, id int64) (User, error) {
	return queryRow(ctx, q.q, scanUser, `SELECT `+userCols+` FROM users WHERE id = ?`, id)
}
func (q *Queries) CreateUser(ctx context.Context, email, role, lang string) (User, error) {
	return queryRow(ctx, q.q, scanUser, `INSERT INTO users (email, role, lang) VALUES (?, ?, ?) RETURNING `+userCols, email, role, lang)
}
func (q *Queries) UpdateUserName(ctx context.Context, name string, id int64) (User, error) {
	return queryRow(ctx, q.q, scanUser, `UPDATE users SET name = ? WHERE id = ? RETURNING `+userCols, name, id)
}
func (q *Queries) SetUserNotify(ctx context.Context, on, id int64) (User, error) {
	return queryRow(ctx, q.q, scanUser, `UPDATE users SET notify_status = ? WHERE id = ? RETURNING `+userCols, on, id)
}
func (q *Queries) SetUserLang(ctx context.Context, lang string, id int64) (User, error) {
	return queryRow(ctx, q.q, scanUser, `UPDATE users SET lang = ? WHERE id = ? RETURNING `+userCols, lang, id)
}
func (q *Queries) SetUserRole(ctx context.Context, role string, id int64) error {
	return exec(ctx, q.q, `UPDATE users SET role = ? WHERE id = ?`, role, id)
}
func (q *Queries) CountAdmins(ctx context.Context) (int64, error) {
	return scalar[int64](ctx, q.q, `SELECT COUNT(*) FROM users WHERE role = 'admin'`)
}
func (q *Queries) ListAdmins(ctx context.Context) ([]User, error) {
	return queryRows(ctx, q.q, scanUser, `SELECT `+userCols+` FROM users WHERE role = 'admin'`)
}
func (q *Queries) ListUsers(ctx context.Context) ([]User, error) {
	return queryRows(ctx, q.q, scanUser, `SELECT `+userCols+` FROM users ORDER BY CASE WHEN role = 'admin' THEN 0 ELSE 1 END, created_at DESC`)
}
func (q *Queries) CreateSession(ctx context.Context, tokenHash string, userID, expiresAt, createdAt int64) error {
	return exec(ctx, q.q, `INSERT INTO sessions (token_hash, user_id, expires_at, created_at) VALUES (?, ?, ?, ?)`, tokenHash, userID, expiresAt, createdAt)
}
func (q *Queries) GetSessionUser(ctx context.Context, tokenHash string, now, minCreated int64) (User, int64, error) {
	var u User
	var exp int64
	err := q.q.QueryRowContext(ctx,
		`SELECT u.id, u.email, u.name, u.role, u.notify_status, u.lang, u.created_at, s.expires_at
		 FROM sessions s JOIN users u ON u.id = s.user_id
		 WHERE s.token_hash = ? AND s.expires_at > ? AND s.created_at > ?`,
		tokenHash, now, minCreated).Scan(&u.ID, &u.Email, &u.Name, &u.Role, &u.NotifyStatus, &u.Lang, &u.CreatedAt, &exp)
	return u, exp, err
}
func (q *Queries) ExtendSession(ctx context.Context, expiresAt int64, tokenHash string) error {
	return exec(ctx, q.q, `UPDATE sessions SET expires_at = ? WHERE token_hash = ?`, expiresAt, tokenHash)
}
func (q *Queries) DeleteSession(ctx context.Context, tokenHash string) error {
	return exec(ctx, q.q, `DELETE FROM sessions WHERE token_hash = ?`, tokenHash)
}
func (q *Queries) DeleteUserSessions(ctx context.Context, userID int64) error {
	return exec(ctx, q.q, `DELETE FROM sessions WHERE user_id = ?`, userID)
}
func (q *Queries) DeleteExpiredSessions(ctx context.Context, now int64) error {
	return exec(ctx, q.q, `DELETE FROM sessions WHERE expires_at <= ?`, now)
}

// ---- login tokens & api tokens ----

func (q *Queries) CountRecentLoginTokens(ctx context.Context, email string, since int64) (int64, error) {
	return scalar[int64](ctx, q.q, `SELECT COUNT(*) FROM login_tokens WHERE email = ? AND created_at > ?`, email, since)
}
func (q *Queries) DeleteLoginTokensForEmail(ctx context.Context, email string) error {
	return exec(ctx, q.q, `DELETE FROM login_tokens WHERE email = ?`, email)
}
func (q *Queries) CreateLoginToken(ctx context.Context, tokenHash, email string, expiresAt int64, lang, intentHash, codeHash string) error {
	return exec(ctx, q.q,
		`INSERT INTO login_tokens (token_hash, email, expires_at, lang, intent_hash, code_hash) VALUES (?, ?, ?, ?, ?, ?)`,
		tokenHash, email, expiresAt, lang, intentHash, codeHash)
}
func (q *Queries) UseLoginToken(ctx context.Context, tokenHash string, now int64, intentHash string) (email, lang string, err error) {
	err = q.q.QueryRowContext(ctx,
		`UPDATE login_tokens SET used_at = ?
		 WHERE token_hash = ? AND used_at IS NULL AND expires_at > ? AND intent_hash IS NOT NULL AND intent_hash = ?
		 RETURNING email, lang`, now, tokenHash, now, intentHash).Scan(&email, &lang)
	return email, lang, err
}
func (q *Queries) DeleteOldLoginTokens(ctx context.Context, before int64) error {
	return exec(ctx, q.q, `DELETE FROM login_tokens WHERE expires_at <= ?`, before)
}
func (q *Queries) DeleteOldLoginCodeFailures(ctx context.Context, before int64) error {
	return exec(ctx, q.q, `DELETE FROM login_code_failures WHERE window_start < ?`, before)
}
func (q *Queries) CreateAPIToken(ctx context.Context, name, tokenHash, prefix, scope string, userID int64) (id, createdAt int64, err error) {
	err = q.q.QueryRowContext(ctx,
		`INSERT INTO api_tokens (name, token_hash, prefix, scope, user_id) VALUES (?, ?, ?, ?, ?) RETURNING id, created_at`,
		name, tokenHash, prefix, scope, userID).Scan(&id, &createdAt)
	return id, createdAt, err
}
func (q *Queries) CountActiveAPITokens(ctx context.Context) (int64, error) {
	return scalar[int64](ctx, q.q, `SELECT COUNT(*) FROM api_tokens WHERE revoked_at IS NULL`)
}
func (q *Queries) ListAPITokens(ctx context.Context) ([]APITokenRow, error) {
	return queryRows(ctx, q.q, func(r scannable) (APITokenRow, error) {
		var t APITokenRow
		return t, r.Scan(&t.ID, &t.Name, &t.Prefix, &t.Scope, &t.UserID, &t.UserEmail, &t.CreatedAt, &t.LastUsedAt)
	}, `SELECT t.id, t.name, t.prefix, t.scope, t.user_id, u.email, t.created_at, t.last_used_at
		FROM api_tokens t JOIN users u ON u.id = t.user_id WHERE t.revoked_at IS NULL ORDER BY t.id DESC`)
}
func (q *Queries) RevokeAPIToken(ctx context.Context, id, now int64) (int64, error) {
	return execRows(ctx, q.q, `UPDATE api_tokens SET revoked_at = ? WHERE id = ? AND revoked_at IS NULL`, now, id)
}
func (q *Queries) GetLiveAPITokenUser(ctx context.Context, tokenHash string) (tokenID int64, scope string, u User, err error) {
	err = q.q.QueryRowContext(ctx,
		`SELECT t.id, t.scope, u.id, u.email, u.name, u.role, u.notify_status, u.lang, u.created_at
		 FROM api_tokens t JOIN users u ON u.id = t.user_id WHERE t.token_hash = ? AND t.revoked_at IS NULL`,
		tokenHash).Scan(&tokenID, &scope, &u.ID, &u.Email, &u.Name, &u.Role, &u.NotifyStatus, &u.Lang, &u.CreatedAt)
	return tokenID, scope, u, err
}
func (q *Queries) TouchAPIToken(ctx context.Context, id, now int64) error {
	return exec(ctx, q.q, `UPDATE api_tokens SET last_used_at = ? WHERE id = ? AND (last_used_at IS NULL OR last_used_at < ? - 60)`, now, id, now)
}

// ---- settings, categories, statuses ----

func (q *Queries) ListSettings(ctx context.Context) (map[string]string, error) {
	rows, err := q.q.QueryContext(ctx, `SELECT key, value FROM site_settings`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]string{}
	for rows.Next() {
		var k, v string
		if err := rows.Scan(&k, &v); err != nil {
			return nil, err
		}
		out[k] = v
	}
	return out, rows.Err()
}
func (q *Queries) UpsertSetting(ctx context.Context, key, value string) error {
	return exec(ctx, q.q, `INSERT INTO site_settings (key, value) VALUES (?, ?) ON CONFLICT(key) DO UPDATE SET value = excluded.value`, key, value)
}
func (q *Queries) ListCategories(ctx context.Context) ([]Category, error) {
	return queryRows(ctx, q.q, scanCategory, `SELECT id, slug, name, position, created_at FROM categories ORDER BY position, id`)
}
func (q *Queries) GetCategory(ctx context.Context, id int64) (Category, error) {
	return queryRow(ctx, q.q, scanCategory, `SELECT id, slug, name, position, created_at FROM categories WHERE id = ?`, id)
}
func (q *Queries) GetCategoryBySlug(ctx context.Context, slug string) (Category, error) {
	return queryRow(ctx, q.q, scanCategory, `SELECT id, slug, name, position, created_at FROM categories WHERE slug = ?`, slug)
}
func (q *Queries) CreateCategory(ctx context.Context, slug, name string, pos int64) (Category, error) {
	return queryRow(ctx, q.q, scanCategory, `INSERT INTO categories (slug, name, position) VALUES (?, ?, ?) RETURNING id, slug, name, position, created_at`, slug, name, pos)
}
func (q *Queries) UpdateCategory(ctx context.Context, slug, name string, pos, id int64) (Category, error) {
	return queryRow(ctx, q.q, scanCategory, `UPDATE categories SET slug = ?, name = ?, position = ? WHERE id = ? RETURNING id, slug, name, position, created_at`, slug, name, pos, id)
}
func (q *Queries) DeleteCategory(ctx context.Context, id int64) error {
	return exec(ctx, q.q, `DELETE FROM categories WHERE id = ?`, id)
}

func (q *Queries) ListStatuses(ctx context.Context) ([]Status, error) {
	return queryRows(ctx, q.q, scanStatus, `SELECT slug, name, kind, position, post_count FROM statuses
		ORDER BY CASE kind WHEN 'open' THEN 0 WHEN 'planned' THEN 1 WHEN 'in_progress' THEN 2 WHEN 'done' THEN 3 ELSE 4 END, position, slug`)
}
func (q *Queries) GetStatus(ctx context.Context, slug string) (Status, error) {
	return queryRow(ctx, q.q, scanStatus, `SELECT slug, name, kind, position, post_count FROM statuses WHERE slug = ?`, slug)
}
func (q *Queries) GetDefaultStatus(ctx context.Context) (Status, error) {
	return queryRow(ctx, q.q, scanStatus, `SELECT slug, name, kind, position, post_count FROM statuses WHERE kind = 'open' ORDER BY position, slug LIMIT 1`)
}
func (q *Queries) CountStatusesByKind(ctx context.Context, kind string) (int64, error) {
	return scalar[int64](ctx, q.q, `SELECT COUNT(*) FROM statuses WHERE kind = ?`, kind)
}
func (q *Queries) NextStatusPosition(ctx context.Context, kind string) (int64, error) {
	return scalar[int64](ctx, q.q, `SELECT COALESCE(MAX(position), -1) + 1 FROM statuses WHERE kind = ?`, kind)
}
func (q *Queries) CreateStatus(ctx context.Context, slug, name, kind string, pos int64) (Status, error) {
	return queryRow(ctx, q.q, scanStatus, `INSERT INTO statuses (slug, name, kind, position) VALUES (?, ?, ?, ?) RETURNING slug, name, kind, position, post_count`, slug, name, kind, pos)
}
func (q *Queries) RenameStatus(ctx context.Context, name, slug string) (Status, error) {
	return queryRow(ctx, q.q, scanStatus, `UPDATE statuses SET name = ? WHERE slug = ? RETURNING slug, name, kind, position, post_count`, name, slug)
}
func (q *Queries) CountStatusPosts(ctx context.Context, slug string) (int64, error) {
	return scalar[int64](ctx, q.q, `SELECT post_count FROM statuses WHERE slug = ?`, slug)
}
func (q *Queries) MoveStatusPosts(ctx context.Context, kind, toSlug, fromSlug string) error {
	return exec(ctx, q.q, `UPDATE posts SET status = ?, status_key = ? WHERE status_key = ?`, kind, toSlug, fromSlug)
}
func (q *Queries) MoveStatusNotifications(ctx context.Context, toSlug, fromSlug string) error {
	return exec(ctx, q.q, `UPDATE notifications SET status = ? WHERE status = ?`, toSlug, fromSlug)
}
func (q *Queries) DeleteStatus(ctx context.Context, slug string) error {
	return exec(ctx, q.q, `DELETE FROM statuses WHERE slug = ?`, slug)
}

// ---- posts & votes ----

func (q *Queries) GetPostSubmission(ctx context.Context, actorID int64, submissionID string) (sql.NullInt64, error) {
	return scalar[sql.NullInt64](ctx, q.q, `SELECT post_id FROM post_submissions WHERE actor_id = ? AND submission_id = ?`, actorID, submissionID)
}

func (q *Queries) RecordPostSubmission(ctx context.Context, actorID int64, submissionID string, postID int64) error {
	return exec(ctx, q.q, `INSERT INTO post_submissions (actor_id, submission_id, post_id) VALUES (?, ?, ?)`, actorID, submissionID, postID)
}

func (q *Queries) CreatePost(ctx context.Context, authorID int64, categoryID sql.NullInt64, title, body, status, statusKey string) (int64, error) {
	return scalar[int64](ctx, q.q, `INSERT INTO posts (author_id, category_id, title, body, status, status_key) VALUES (?, ?, ?, ?, ?, ?) RETURNING id`,
		authorID, categoryID, title, body, status, statusKey)
}
func (q *Queries) ImportPost(ctx context.Context, authorID int64, categoryID sql.NullInt64, title, body, status, statusKey, response string, responseBy sql.NullInt64, voteCount, createdAt, updatedAt int64) (int64, error) {
	return scalar[int64](ctx, q.q,
		`INSERT INTO posts (author_id, category_id, title, body, status, status_key, response, response_by, vote_count, comment_count, created_at, updated_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, 0, ?, ?) RETURNING id`,
		authorID, categoryID, title, body, status, statusKey, response, responseBy, voteCount, createdAt, updatedAt)
}
func (q *Queries) GetPost(ctx context.Context, viewerID, id int64) (PostDetail, error) {
	var p PostDetail
	err := q.q.QueryRowContext(ctx, `
		SELECT p.id, p.author_id, p.category_id, p.merged_into_id, p.title, p.body,
		       p.status, COALESCE(p.status_key, p.status), p.response, p.response_by,
		       p.vote_count, p.comment_count, p.changelog_published_at, p.created_at, p.updated_at,
		       COALESCE(a.name, ''), COALESCE(r.name, ''), COALESCE(c.slug, ''), COALESCE(c.name, ''),
		       COALESCE(mt.title, ''), COALESCE(st.name, ''),
		       CASE WHEN ? > 0 THEN EXISTS (SELECT 1 FROM votes v WHERE v.post_id = p.id AND v.user_id = ?) ELSE 0 END,
		       CASE WHEN ? > 0 THEN EXISTS (SELECT 1 FROM post_follows f WHERE f.post_id = p.id AND f.user_id = ?) ELSE 0 END
		FROM posts p JOIN users a ON a.id = p.author_id LEFT JOIN users r ON r.id = p.response_by
		LEFT JOIN categories c ON c.id = p.category_id LEFT JOIN posts mt ON mt.id = p.merged_into_id
		LEFT JOIN statuses st ON st.slug = p.status_key WHERE p.id = ?`,
		viewerID, viewerID, viewerID, viewerID, id).Scan(
		&p.ID, &p.AuthorID, &p.CategoryID, &p.MergedIntoID, &p.Title, &p.Body,
		&p.Status, &p.StatusKey, &p.Response, &p.ResponseBy,
		&p.VoteCount, &p.CommentCount, &p.ChangelogPublishedAt, &p.CreatedAt, &p.UpdatedAt,
		&p.AuthorName, &p.ResponseByName, &p.CategorySlug, &p.CategoryName,
		&p.MergedIntoTitle, &p.StatusName, &p.Voted, &p.IsFollowing)
	return p, err
}
func (q *Queries) GetPostMeta(ctx context.Context, id int64) (PostMeta, error) {
	var m PostMeta
	err := q.q.QueryRowContext(ctx,
		`SELECT id, author_id, status, status_key, title, response, response_by, vote_count, category_id, merged_into_id, changelog_published_at, updated_at FROM posts WHERE id = ?`, id).
		Scan(&m.ID, &m.AuthorID, &m.Status, &m.StatusKey, &m.Title, &m.Response, &m.ResponseBy,
			&m.VoteCount, &m.CategoryID, &m.MergedIntoID, &m.ChangelogPublishedAt, &m.UpdatedAt)
	return m, err
}
func (q *Queries) UpdatePost(ctx context.Context, title, body string, categoryID sql.NullInt64, id int64) error {
	return exec(ctx, q.q, `UPDATE posts SET title = ?, body = ?, category_id = ?, updated_at = MAX(updated_at + 1, unixepoch()) WHERE id = ?`, title, body, categoryID, id)
}
func (q *Queries) DeletePost(ctx context.Context, id int64) error {
	return exec(ctx, q.q, `DELETE FROM posts WHERE id = ?`, id)
}
func (q *Queries) SetPostStatus(ctx context.Context, status, statusKey, response string, responseBy sql.NullInt64, id int64) error {
	return exec(ctx, q.q, `UPDATE posts SET status = ?, status_key = ?, response = ?, response_by = ?, updated_at = MAX(updated_at + 1, unixepoch()) WHERE id = ?`,
		status, statusKey, response, responseBy, id)
}
func (q *Queries) SetPostCategory(ctx context.Context, categoryID sql.NullInt64, id int64) error {
	return exec(ctx, q.q, `UPDATE posts SET category_id = ?, updated_at = MAX(updated_at + 1, unixepoch()) WHERE id = ?`, categoryID, id)
}
func (q *Queries) ListChangelog(ctx context.Context, limit int64) ([]PostDetail, error) {
	return queryRows(ctx, q.q, func(r scannable) (PostDetail, error) {
		var p PostDetail
		return p, r.Scan(&p.ID, &p.AuthorID, &p.CategoryID, &p.Title, &p.Status, &p.StatusKey,
			&p.Response, &p.VoteCount, &p.CommentCount, &p.ChangelogPublishedAt, &p.CreatedAt, &p.UpdatedAt,
			&p.AuthorName, &p.CategorySlug, &p.CategoryName, &p.StatusName)
	}, `SELECT p.id, p.author_id, p.category_id, p.title, p.status, COALESCE(p.status_key, p.status),
		       p.response, p.vote_count, p.comment_count, p.changelog_published_at, p.created_at, p.updated_at,
		       COALESCE(a.name, ''), COALESCE(c.slug, ''), COALESCE(c.name, ''), COALESCE(st.name, '')
		FROM posts p INDEXED BY posts_changelog JOIN users a ON a.id = p.author_id
		LEFT JOIN categories c ON c.id = p.category_id LEFT JOIN statuses st ON st.slug = p.status_key
		WHERE p.changelog_published_at IS NOT NULL AND p.status = 'done' AND p.merged_into_id IS NULL
		ORDER BY p.changelog_published_at DESC, p.id DESC LIMIT ?`, limit)
}
func (q *Queries) PublishPostChangelog(ctx context.Context, at, id int64) error {
	return exec(ctx, q.q, `UPDATE posts SET changelog_published_at = COALESCE(changelog_published_at, ?) WHERE id = ?`, at, id)
}
func (q *Queries) UnpublishPostChangelog(ctx context.Context, id int64) error {
	return exec(ctx, q.q, `UPDATE posts SET changelog_published_at = NULL WHERE id = ?`, id)
}
func (q *Queries) MergeVotes(ctx context.Context, targetID, sourceID int64) error {
	return exec(ctx, q.q, `INSERT OR IGNORE INTO votes (post_id, user_id, created_at) SELECT ?, user_id, created_at FROM votes WHERE post_id = ?`, targetID, sourceID)
}
func (q *Queries) FlattenMergedInto(ctx context.Context, targetID, sourceID int64) error {
	return exec(ctx, q.q, `UPDATE posts SET merged_into_id = ? WHERE merged_into_id = ?`, targetID, sourceID)
}
func (q *Queries) ListMergedSourceIDs(ctx context.Context, targetID int64) ([]int64, error) {
	return queryRows(ctx, q.q, func(r scannable) (int64, error) { var id int64; return id, r.Scan(&id) },
		`SELECT id FROM posts WHERE merged_into_id = ? ORDER BY id`, targetID)
}
func (q *Queries) CountVoteOverlap(ctx context.Context, sourceID, targetID int64) (int64, error) {
	return scalar[int64](ctx, q.q, `SELECT COUNT(*) FROM votes s JOIN votes t ON t.user_id = s.user_id WHERE s.post_id = ? AND t.post_id = ?`, sourceID, targetID)
}
func (q *Queries) SetPostMergedInto(ctx context.Context, targetID, id int64) error {
	return exec(ctx, q.q, `UPDATE posts SET merged_into_id = ?, updated_at = MAX(updated_at + 1, unixepoch()) WHERE id = ?`, targetID, id)
}
func (q *Queries) AddVoteCount(ctx context.Context, delta, id int64) (int64, error) {
	return scalar[int64](ctx, q.q, `UPDATE posts SET vote_count = vote_count + ? WHERE id = ? RETURNING vote_count`, delta, id)
}
func (q *Queries) AddCommentCount(ctx context.Context, delta, id int64) error {
	return exec(ctx, q.q, `UPDATE posts SET comment_count = comment_count + ? WHERE id = ?`, delta, id)
}
func (q *Queries) CountPostsByAuthorSince(ctx context.Context, authorID, since int64) (int64, error) {
	return scalar[int64](ctx, q.q, `SELECT COUNT(*) FROM posts WHERE author_id = ? AND created_at > ?`, authorID, since)
}
func (q *Queries) InsertVote(ctx context.Context, postID, userID int64) (int64, error) {
	return execRows(ctx, q.q, `INSERT INTO votes (post_id, user_id) VALUES (?, ?) ON CONFLICT DO NOTHING`, postID, userID)
}
func (q *Queries) DeleteVote(ctx context.Context, postID, userID int64) (int64, error) {
	return execRows(ctx, q.q, `DELETE FROM votes WHERE post_id = ? AND user_id = ?`, postID, userID)
}
func (q *Queries) ListSubscribers(ctx context.Context, postID int64) ([]Subscriber, error) {
	return queryRows(ctx, q.q, scanSubscriber, `SELECT DISTINCT u.id, u.email, u.lang FROM users u
		WHERE u.notify_status = 1 AND (u.id = (SELECT author_id FROM posts WHERE id = ?) OR u.id IN (SELECT user_id FROM votes WHERE post_id = ?))`, postID, postID)
}

// ---- post events ----

func (q *Queries) InsertPostEvent(ctx context.Context, postID, actorID int64, kind, fromStatus, fromKind, toStatus, toKind string, at int64) error {
	return exec(ctx, q.q, `INSERT INTO post_events (post_id, actor_id, kind, from_status, from_kind, to_status, to_kind, created_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
		postID, actorID, kind, fromStatus, fromKind, toStatus, toKind, at)
}

// InsertCreatedEvent stamps the event with the post's own created_at so the
// timeline and the idea cannot disagree about when it started.
func (q *Queries) InsertCreatedEvent(ctx context.Context, postID, actorID int64, toStatus, toKind string) error {
	return exec(ctx, q.q, `INSERT INTO post_events (post_id, actor_id, kind, to_status, to_kind, created_at)
		SELECT id, ?, 'created', ?, ?, created_at FROM posts WHERE id = ?`, actorID, toStatus, toKind, postID)
}

// InsertStatusMoveEvents records a bulk remap (deleting a status) without
// pretending each idea was shipped again.
func (q *Queries) InsertStatusMoveEvents(ctx context.Context, actorID int64, fromStatus, fromKind, toStatus, toKind string, at int64) error {
	return exec(ctx, q.q, `INSERT INTO post_events (post_id, actor_id, kind, from_status, from_kind, to_status, to_kind, created_at)
		SELECT id, ?, 'status_moved', ?, ?, ?, ?, ? FROM posts WHERE status_key = ?`,
		actorID, fromStatus, fromKind, toStatus, toKind, at, fromStatus)
}

func (q *Queries) ListPostEvents(ctx context.Context, postID, limit int64) ([]PostEventRow, error) {
	return queryRows(ctx, q.q, func(r scannable) (PostEventRow, error) {
		var e PostEventRow
		return e, r.Scan(&e.ID, &e.PostID, &e.ActorID, &e.Kind, &e.FromStatus, &e.FromKind, &e.ToStatus, &e.ToKind, &e.CreatedAt, &e.ActorName)
	}, `SELECT e.id, e.post_id, e.actor_id, e.kind, e.from_status, e.from_kind, e.to_status, e.to_kind, e.created_at, COALESCE(u.name, '')
		FROM post_events e LEFT JOIN users u ON u.id = e.actor_id
		WHERE e.post_id = ? ORDER BY e.id DESC LIMIT ?`, postID, limit)
}

func (q *Queries) FirstResponseDurations(ctx context.Context) ([]int64, error) {
	return queryRows(ctx, q.q, scanID, `
		SELECT e.created_at - p.created_at
		FROM post_events e JOIN posts p ON p.id = e.post_id
		WHERE e.kind = 'response' AND p.merged_into_id IS NULL AND e.created_at >= p.created_at
		  AND NOT EXISTS (
			SELECT 1 FROM post_events e2
			WHERE e2.post_id = e.post_id AND e2.kind = 'response' AND e2.id < e.id
		  )`)
}

func (q *Queries) ShipDurations(ctx context.Context) ([]int64, error) {
	return queryRows(ctx, q.q, scanID, `
		SELECT e.created_at - p.created_at
		FROM post_events e JOIN posts p ON p.id = e.post_id
		WHERE e.kind = 'status' AND e.to_kind = 'done' AND p.merged_into_id IS NULL AND e.created_at >= p.created_at
		  AND NOT EXISTS (
			SELECT 1 FROM post_events e2
			WHERE e2.post_id = e.post_id AND e2.kind = 'status' AND e2.to_kind = 'done' AND e2.id < e.id
		  )`)
}

// ---- comments ----

func scanComment(r scannable) (CommentRow, error) {
	var c CommentRow
	return c, r.Scan(&c.ID, &c.PostID, &c.AuthorID, &c.Body, &c.EditedAt, &c.CreatedAt)
}
func (q *Queries) CreateComment(ctx context.Context, postID, authorID int64, body string) (CommentRow, error) {
	return queryRow(ctx, q.q, scanComment, `INSERT INTO comments (post_id, author_id, body) VALUES (?, ?, ?) RETURNING id, post_id, author_id, body, edited_at, created_at`, postID, authorID, body)
}
func (q *Queries) ImportComment(ctx context.Context, postID, authorID int64, body string, createdAt int64) (int64, error) {
	return scalar[int64](ctx, q.q, `INSERT INTO comments (post_id, author_id, body, created_at) VALUES (?, ?, ?, ?) RETURNING id`, postID, authorID, body, createdAt)
}
func (q *Queries) GetComment(ctx context.Context, id int64) (CommentRow, error) {
	return queryRow(ctx, q.q, scanComment, `SELECT id, post_id, author_id, body, edited_at, created_at FROM comments WHERE id = ?`, id)
}
func (q *Queries) ListComments(ctx context.Context, postID, before, limit int64) ([]CommentRow, error) {
	return queryRows(ctx, q.q, func(r scannable) (CommentRow, error) {
		var c CommentRow
		return c, r.Scan(&c.ID, &c.PostID, &c.AuthorID, &c.Body, &c.EditedAt, &c.CreatedAt, &c.AuthorName, &c.AuthorRole)
	}, `SELECT c.id, c.post_id, c.author_id, c.body, c.edited_at, c.created_at, COALESCE(u.name, ''), u.role
		FROM comments c JOIN users u ON u.id = c.author_id WHERE c.post_id = ? AND (? = 0 OR c.id < ?) ORDER BY c.id DESC LIMIT ?`, postID, before, before, limit)
}
func (q *Queries) EditComment(ctx context.Context, body string, editedAt, id int64) error {
	return exec(ctx, q.q, `UPDATE comments SET body = ?, edited_at = ? WHERE id = ?`, body, editedAt, id)
}
func (q *Queries) DeleteComment(ctx context.Context, id int64) error {
	return exec(ctx, q.q, `DELETE FROM comments WHERE id = ?`, id)
}
func (q *Queries) ListCommentSubscribers(ctx context.Context, postID int64) ([]Subscriber, error) {
	return queryRows(ctx, q.q, scanSubscriber, `SELECT DISTINCT u.id, u.email, u.lang FROM users u
		WHERE u.notify_status = 1 AND (u.id = (SELECT author_id FROM posts WHERE id = ?) OR u.id IN (SELECT author_id FROM comments WHERE post_id = ?))`, postID, postID)
}

// ---- attachments ----

func (q *Queries) CreateAttachment(ctx context.Context, uploaderID int64, filename, origName, mime string, sizeBytes, width, height int64) (Attachment, error) {
	return queryRow(ctx, q.q, scanAttachment,
		`INSERT INTO attachments (uploader_id, filename, orig_name, mime, size_bytes, width, height) VALUES (?, ?, ?, ?, ?, ?, ?) RETURNING `+attCols,
		uploaderID, filename, origName, mime, sizeBytes, width, height)
}
func (q *Queries) GetAttachment(ctx context.Context, id int64) (Attachment, error) {
	return queryRow(ctx, q.q, scanAttachment, `SELECT `+attCols+` FROM attachments WHERE id = ?`, id)
}
func (q *Queries) ListPostAttachments(ctx context.Context, postID int64) ([]Attachment, error) {
	return queryRows(ctx, q.q, scanAttachment, `SELECT `+attCols+` FROM attachments WHERE post_id = ? ORDER BY id`, postID)
}
func (q *Queries) ListAttachmentsByPosts(ctx context.Context, postIDs []int64) (map[int64][]Attachment, error) {
	out := map[int64][]Attachment{}
	if len(postIDs) == 0 {
		return out, nil
	}
	args := make([]any, len(postIDs))
	for i, id := range postIDs {
		args[i] = id
	}
	atts, err := queryRows(ctx, q.q, scanAttachment, `SELECT `+attCols+` FROM attachments WHERE post_id IN (`+fmtIn(len(postIDs))+`) ORDER BY id`, args...)
	for _, a := range atts {
		if a.PostID.Valid {
			out[a.PostID.Int64] = append(out[a.PostID.Int64], a)
		}
	}
	return out, err
}
func (q *Queries) ListCommentAttachments(ctx context.Context, commentID int64) ([]Attachment, error) {
	return queryRows(ctx, q.q, scanAttachment, `SELECT `+attCols+` FROM attachments WHERE comment_id = ? ORDER BY id`, commentID)
}
func (q *Queries) ListCommentAttachmentsBetween(ctx context.Context, postID, minID, maxID int64) ([]Attachment, error) {
	return queryRows(ctx, q.q, scanAttachment, `
		SELECT a.id, a.post_id, a.comment_id, a.uploader_id, a.filename, a.orig_name, a.mime, a.size_bytes, a.width, a.height, a.created_at
		FROM attachments a JOIN comments c ON c.id = a.comment_id WHERE c.post_id = ? AND c.id >= ? AND c.id <= ? ORDER BY a.id`, postID, minID, maxID)
}
func (q *Queries) AttachToPost(ctx context.Context, postID, id, uploaderID int64) (int64, error) {
	return execRows(ctx, q.q, `UPDATE attachments SET post_id = ? WHERE id = ? AND uploader_id = ? AND post_id IS NULL AND comment_id IS NULL`, postID, id, uploaderID)
}
func (q *Queries) AttachToComment(ctx context.Context, commentID, id, uploaderID int64) (int64, error) {
	return execRows(ctx, q.q, `UPDATE attachments SET comment_id = ? WHERE id = ? AND uploader_id = ? AND post_id IS NULL AND comment_id IS NULL`, commentID, id, uploaderID)
}
func (q *Queries) DeleteAttachment(ctx context.Context, id int64) error {
	return exec(ctx, q.q, `DELETE FROM attachments WHERE id = ?`, id)
}
func (q *Queries) DeletePostAttachment(ctx context.Context, id, postID int64) (int64, error) {
	return execRows(ctx, q.q, `DELETE FROM attachments WHERE id = ? AND post_id = ?`, id, postID)
}
func (q *Queries) SumAttachmentBytes(ctx context.Context) (int64, error) {
	return scalar[int64](ctx, q.q, `SELECT CAST(COALESCE(SUM(size_bytes), 0) AS INTEGER) FROM attachments`)
}
func scanStr(r scannable) (string, error) { var s string; return s, r.Scan(&s) }
func (q *Queries) ListAttachmentFilenames(ctx context.Context) ([]string, error) {
	return queryRows(ctx, q.q, scanStr, `SELECT filename FROM attachments`)
}
func (q *Queries) ListAttachmentFilenamesByPost(ctx context.Context, postID int64) ([]string, error) {
	return queryRows(ctx, q.q, scanStr, `SELECT filename FROM attachments WHERE post_id = ? OR comment_id IN (SELECT id FROM comments WHERE post_id = ?)`, postID, postID)
}
func (q *Queries) ListAttachmentFilenamesByComment(ctx context.Context, commentID int64) ([]string, error) {
	return queryRows(ctx, q.q, scanStr, `SELECT filename FROM attachments WHERE comment_id = ?`, commentID)
}
func (q *Queries) ListOrphanAttachmentsBefore(ctx context.Context, before int64) ([]Attachment, error) {
	return queryRows(ctx, q.q, func(r scannable) (Attachment, error) {
		var a Attachment
		return a, r.Scan(&a.ID, &a.Filename)
	}, `SELECT id, filename FROM attachments WHERE post_id IS NULL AND comment_id IS NULL AND created_at <= ?`, before)
}
func (q *Queries) DeleteOrphanAttachment(ctx context.Context, id int64) (int64, error) {
	return execRows(ctx, q.q, `DELETE FROM attachments WHERE id = ? AND post_id IS NULL AND comment_id IS NULL`, id)
}

// ---- follows, notifications, export, sitemap ----

func (q *Queries) InsertPostFollow(ctx context.Context, postID, userID int64) error {
	return exec(ctx, q.q, `INSERT INTO post_follows (post_id, user_id) VALUES (?, ?) ON CONFLICT DO NOTHING`, postID, userID)
}
func (q *Queries) DeletePostFollow(ctx context.Context, postID, userID int64) (int64, error) {
	return execRows(ctx, q.q, `DELETE FROM post_follows WHERE post_id = ? AND user_id = ?`, postID, userID)
}
func (q *Queries) CopyPostFollows(ctx context.Context, targetID, sourceID int64) error {
	return exec(ctx, q.q, `INSERT INTO post_follows (post_id, user_id, created_at) SELECT ?, user_id, created_at FROM post_follows WHERE post_id = ? ON CONFLICT DO NOTHING`, targetID, sourceID)
}
func (q *Queries) DeletePostFollows(ctx context.Context, postID int64) error {
	return exec(ctx, q.q, `DELETE FROM post_follows WHERE post_id = ?`, postID)
}
func scanID(r scannable) (int64, error) { var id int64; return id, r.Scan(&id) }
func (q *Queries) ListStatusNotificationUserIDs(ctx context.Context, postID int64) ([]int64, error) {
	return queryRows(ctx, q.q, scanID, `SELECT DISTINCT u.id FROM users u WHERE u.id = (SELECT author_id FROM posts WHERE id = ?) OR u.id IN (SELECT user_id FROM votes WHERE post_id = ?) OR u.id IN (SELECT user_id FROM post_follows WHERE post_id = ?)`, postID, postID, postID)
}
func (q *Queries) ListCommentNotificationUserIDs(ctx context.Context, postID int64) ([]int64, error) {
	return queryRows(ctx, q.q, scanID, `SELECT DISTINCT u.id FROM users u WHERE u.id = (SELECT author_id FROM posts WHERE id = ?) OR u.id IN (SELECT author_id FROM comments WHERE post_id = ?) OR u.id IN (SELECT user_id FROM post_follows WHERE post_id = ?)`, postID, postID, postID)
}
func (q *Queries) CreateNotification(ctx context.Context, userID, postID int64, commentID sql.NullInt64, kind, status string) error {
	return exec(ctx, q.q, `INSERT INTO notifications (user_id, post_id, comment_id, kind, status) VALUES (?, ?, ?, ?, ?)`, userID, postID, commentID, kind, status)
}
func (q *Queries) CreateStatusNotificationsBatch(ctx context.Context, actorID, postID int64, status string) error {
	return exec(ctx, q.q, `INSERT INTO notifications (user_id, post_id, kind, status) SELECT DISTINCT u.id, ?, 'status', ? FROM users u WHERE u.id != ? AND (u.id = (SELECT author_id FROM posts WHERE id = ?) OR u.id IN (SELECT user_id FROM votes WHERE post_id = ?) OR u.id IN (SELECT user_id FROM post_follows WHERE post_id = ?))`,
		postID, status, actorID, postID, postID, postID)
}
func (q *Queries) CreateCommentNotificationsBatch(ctx context.Context, actorID, postID, commentID int64) error {
	return exec(ctx, q.q, `INSERT INTO notifications (user_id, post_id, comment_id, kind, status) SELECT DISTINCT u.id, ?, ?, 'comment', '' FROM users u WHERE u.id != ? AND (u.id = (SELECT author_id FROM posts WHERE id = ?) OR u.id IN (SELECT author_id FROM comments WHERE post_id = ?) OR u.id IN (SELECT user_id FROM post_follows WHERE post_id = ?))`,
		postID, commentID, actorID, postID, postID, postID)
}
func (q *Queries) ListNotifications(ctx context.Context, userID, before, limit int64) ([]NotificationRow, error) {
	return queryRows(ctx, q.q, func(r scannable) (NotificationRow, error) {
		var n NotificationRow
		return n, r.Scan(&n.ID, &n.Kind, &n.Status, &n.PostID, &n.CommentID, &n.ReadAt, &n.CreatedAt,
			&n.PostTitle, &n.CommentBody, &n.CommentAuthor, &n.StatusName, &n.StatusKind)
	}, `SELECT n.id, n.kind, n.status, n.post_id, n.comment_id, n.read_at, n.created_at,
		       p.title, COALESCE(c.body, ''), COALESCE(u.name, ''), COALESCE(s.name, ''), COALESCE(s.kind, '')
		FROM notifications n JOIN posts p ON p.id = n.post_id LEFT JOIN comments c ON c.id = n.comment_id
		LEFT JOIN users u ON u.id = c.author_id LEFT JOIN statuses s ON s.slug = n.status
		WHERE n.user_id = ? AND (? = 0 OR n.id < ?) ORDER BY n.id DESC LIMIT ?`, userID, before, before, limit)
}
func (q *Queries) CountUnreadNotifications(ctx context.Context, userID int64) (int64, error) {
	return scalar[int64](ctx, q.q, `SELECT COUNT(*) FROM notifications WHERE user_id = ? AND read_at IS NULL`, userID)
}
func (q *Queries) MarkNotificationsRead(ctx context.Context, userID int64) error {
	return exec(ctx, q.q, `UPDATE notifications SET read_at = unixepoch() WHERE user_id = ? AND read_at IS NULL`, userID)
}
func (q *Queries) DeleteCommentNotifications(ctx context.Context, commentID int64) error {
	return exec(ctx, q.q, `DELETE FROM notifications WHERE comment_id = ?`, commentID)
}
func (q *Queries) ExportIdeas(ctx context.Context) ([]ExportIdeaRow, error) {
	return queryRows(ctx, q.q, func(r scannable) (ExportIdeaRow, error) {
		var x ExportIdeaRow
		return x, r.Scan(&x.ID, &x.Title, &x.Body, &x.Status, &x.Category, &x.VoteCount, &x.AuthorEmail, &x.AuthorName, &x.Response, &x.CreatedAt)
	}, `SELECT p.id, p.title, p.body, CAST(COALESCE(NULLIF(st.name, ''), p.status) AS TEXT), CAST(COALESCE(c.name, '') AS TEXT),
		       p.vote_count, CAST(COALESCE(a.email, '') AS TEXT), CAST(COALESCE(a.name, '') AS TEXT), p.response, p.created_at
		FROM posts p LEFT JOIN users a ON a.id = p.author_id LEFT JOIN categories c ON c.id = p.category_id
		LEFT JOIN statuses st ON st.slug = p.status_key WHERE p.merged_into_id IS NULL ORDER BY p.created_at, p.id`)
}
func (q *Queries) ExportComments(ctx context.Context) ([]ExportCommentRow, error) {
	return queryRows(ctx, q.q, func(r scannable) (ExportCommentRow, error) {
		var x ExportCommentRow
		return x, r.Scan(&x.PostTitle, &x.Body, &x.AuthorEmail, &x.AuthorName, &x.CreatedAt)
	}, `SELECT p.title, cm.body, CAST(COALESCE(a.email, '') AS TEXT), CAST(COALESCE(a.name, '') AS TEXT), cm.created_at
		FROM comments cm JOIN posts p ON p.id = cm.post_id AND p.merged_into_id IS NULL LEFT JOIN users a ON a.id = cm.author_id ORDER BY cm.created_at, cm.id`)
}
func (q *Queries) SitemapPosts(ctx context.Context, limit int64) ([]SitemapRow, error) {
	return queryRows(ctx, q.q, func(r scannable) (SitemapRow, error) {
		var x SitemapRow
		return x, r.Scan(&x.ID, &x.Title, &x.UpdatedAt)
	}, `SELECT id, title, updated_at FROM posts WHERE merged_into_id IS NULL ORDER BY updated_at DESC, id DESC LIMIT ?`, limit)
}

func fmtIn(n int) string {
	if n <= 0 {
		return ""
	}
	return "?" + strings.Repeat(",?", n-1)
}
