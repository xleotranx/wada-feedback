package service

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	"wada-feedback/internal/store/db"
)

const maxStatusNameLen = 40

// StatusDef is one named stage. Kind is immutable; Name is not.
type StatusDef struct {
	Slug string `json:"slug"`
	// Empty on the built-in statuses; the UI/email localizes those by Kind.
	Name      string     `json:"name"`
	Kind      StatusKind `json:"kind"`
	Position  int64      `json:"position"`
	PostCount int64      `json:"postCount"`
}

func statusDisplayName(s db.Status) string {
	if s.Name != "" {
		return s.Name
	}
	return statusLabel(langEN, StatusKind(s.Kind))
}

// statusNameTaken rejects a visible name that is already used, either as a
// custom name, a built-in label, or another status's public slug (URLs and CSV
// imports resolve by slug before display name).
func statusNameTaken(rows []db.ListStatusesRow, name, skipSlug string) bool {
	for _, row := range rows {
		if row.Slug == skipSlug {
			continue
		}
		// A status slug is a public identifier (URLs, imports); a different
		// status must not carry it as its visible name.
		if strings.EqualFold(name, row.Slug) {
			return true
		}
		if row.Name != "" {
			if strings.EqualFold(name, row.Name) {
				return true
			}
			continue
		}
		kind := StatusKind(row.Kind)
		if strings.EqualFold(name, statusLabel(langEN, kind)) || strings.EqualFold(name, statusLabel(langVI, kind)) {
			return true
		}
	}
	return false
}

func toStatusDef(s db.Status, postCount int64) *StatusDef {
	return &StatusDef{Slug: s.Slug, Name: s.Name, Kind: StatusKind(s.Kind), Position: s.Position, PostCount: postCount}
}

func (s *Service) ListStatuses(ctx context.Context) ([]StatusDef, error) {
	rows, err := s.store.ListStatuses(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]StatusDef, len(rows))
	for i, r := range rows {
		out[i] = StatusDef{Slug: r.Slug, Name: r.Name, Kind: StatusKind(r.Kind), Position: r.Position, PostCount: r.PostCount}
	}
	return out, nil
}

// CreateStatus adds a named status to a kind. New posts still go to the first
// open status, so adding one never changes where a new idea lands.
func (s *Service) CreateStatus(ctx context.Context, admin *User, name string, kind StatusKind) (*StatusDef, error) {
	if !admin.Admin() {
		return nil, ErrForbidden
	}
	name = cleanLine(name)
	if n := runeLen(name); n < 1 || n > maxStatusNameLen {
		return nil, invalid("invalid_status_name", fmt.Sprintf("Status name must be between 1 and %d characters.", maxStatusNameLen))
	}
	if !kind.Valid() {
		return nil, invalid("invalid_status_kind", "Choose a valid status stage.")
	}
	var created db.Status
	err := s.store.Tx(ctx, func(q *db.Queries) error {
		rows, err := q.ListStatuses(ctx)
		if err != nil {
			return err
		}
		if statusNameTaken(rows, name, "") {
			return ErrStatusExists
		}
		base := Slug(name)
		if base == "" {
			base = "status"
		}
		slug := base
		for suffix := 2; ; suffix++ {
			_, err := q.GetStatus(ctx, slug)
			if isNoRows(err) {
				break
			}
			if err != nil {
				return err
			}
			slug = base + "-" + strconv.Itoa(suffix)
		}
		pos, err := q.NextStatusPosition(ctx, string(kind))
		if err != nil {
			return err
		}
		created, err = q.CreateStatus(ctx, db.CreateStatusParams{
			Slug: slug, Name: name, Kind: string(kind), Position: pos,
		})
		return err
	})
	if err != nil {
		return nil, err
	}
	return toStatusDef(created, 0), nil
}

// RenameStatus changes only the display name; the slug and kind never move.
func (s *Service) RenameStatus(ctx context.Context, admin *User, slug, name string) (*StatusDef, error) {
	if !admin.Admin() {
		return nil, ErrForbidden
	}
	name = cleanLine(name)
	if n := runeLen(name); n < 1 || n > maxStatusNameLen {
		return nil, invalid("invalid_status_name", fmt.Sprintf("Status name must be between 1 and %d characters.", maxStatusNameLen))
	}
	var (
		updated   db.Status
		postCount int64
	)
	err := s.store.Tx(ctx, func(q *db.Queries) error {
		if _, err := q.GetStatus(ctx, slug); isNoRows(err) {
			return ErrStatusNotFound
		} else if err != nil {
			return err
		}
		rows, err := q.ListStatuses(ctx)
		if err != nil {
			return err
		}
		if statusNameTaken(rows, name, slug) {
			return ErrStatusExists
		}
		updated, err = q.RenameStatus(ctx, db.RenameStatusParams{Name: name, Slug: slug})
		if err != nil {
			return err
		}
		postCount, err = q.CountStatusPosts(ctx, nullString(updated.Slug))
		return err
	})
	if err != nil {
		return nil, err
	}
	return toStatusDef(updated, postCount), nil
}

// DeleteStatus removes a status after moving every idea (and inbox row that
// still remembers it) to another status of the same kind. The last status in a
// kind stays, so a new post always has a home and every roadmap column exists.
func (s *Service) DeleteStatus(ctx context.Context, admin *User, slug, moveTo string) error {
	if !admin.Admin() {
		return ErrForbidden
	}
	err := s.store.Tx(ctx, func(q *db.Queries) error {
		source, err := q.GetStatus(ctx, slug)
		if isNoRows(err) {
			return ErrStatusNotFound
		}
		if err != nil {
			return err
		}
		if moveTo == slug {
			return invalid("status_move_kind", "Ideas must move to a different status of the same stage.")
		}
		n, err := q.CountStatusesByKind(ctx, source.Kind)
		if err != nil {
			return err
		}
		if n <= 1 {
			return ErrLastStatusKind
		}
		if moveTo == "" {
			return invalid("status_move_required", "Choose a status to move the ideas to.")
		}
		target, err := q.GetStatus(ctx, moveTo)
		if isNoRows(err) {
			return ErrStatusNotFound
		}
		if err != nil {
			return err
		}
		if target.Kind != source.Kind {
			return invalid("status_move_kind", "Ideas must move to a different status of the same stage.")
		}
		if err := q.MoveStatusPosts(ctx, db.MoveStatusPostsParams{
			Status:      target.Kind,
			StatusKey:   nullString(target.Slug),
			StatusKey_2: nullString(source.Slug),
		}); err != nil {
			return err
		}
		if err := q.MoveStatusNotifications(ctx, db.MoveStatusNotificationsParams{
			Status: target.Slug, Status_2: source.Slug,
		}); err != nil {
			return err
		}
		return q.DeleteStatus(ctx, source.Slug)
	})
	return err
}
