package service

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	"wada-feedback/internal/store/db"
)

const maxCategoryNameLen = 40

// ErrCategoryExists keeps topic names unique the way status names already are:
// CSV imports match a topic by name, so duplicate names would assign ideas to
// one of them arbitrarily.
var ErrCategoryExists = newErr(KindConflict, "category_exists", "A topic with that name already exists.")

type Category struct {
	ID       int64  `json:"id"`
	Slug     string `json:"slug"`
	Name     string `json:"name"`
	Position int64  `json:"position"`
}

func toCategory(c db.Category) Category {
	return Category{ID: c.ID, Slug: c.Slug, Name: c.Name, Position: c.Position}
}

func categoryNameTaken(rows []db.Category, name string, skipID int64) bool {
	for _, c := range rows {
		if c.ID != skipID && strings.EqualFold(name, c.Name) {
			return true
		}
	}
	return false
}

func (s *Service) ListCategories(ctx context.Context) ([]Category, error) {
	rows, err := s.store.ListCategories(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]Category, len(rows))
	for i, r := range rows {
		out[i] = toCategory(r)
	}
	return out, nil
}

func (s *Service) CreateCategory(ctx context.Context, admin *User, name string) (*Category, error) {
	if !admin.Admin() {
		return nil, ErrForbidden
	}
	name = cleanLine(name)
	if n := runeLen(name); n < 1 || n > maxCategoryNameLen {
		return nil, invalid("invalid_category", fmt.Sprintf("Category name must be between 1 and %d characters.", maxCategoryNameLen))
	}
	base := Slug(name)
	if base == "" {
		base = "category"
	}
	var created db.Category
	err := s.store.Tx(ctx, func(q *db.Queries) error {
		existing, err := q.ListCategories(ctx)
		if err != nil {
			return err
		}
		if categoryNameTaken(existing, name, 0) {
			return ErrCategoryExists
		}
		var position int64
		for _, c := range existing {
			if c.Position >= position {
				position = c.Position + 1
			}
		}
		slug := base
		for suffix := 2; ; suffix++ {
			_, err := q.GetCategoryBySlug(ctx, slug)
			if isNoRows(err) {
				break
			}
			if err != nil {
				return err
			}
			slug = base + "-" + strconv.Itoa(suffix)
		}
		created, err = q.CreateCategory(ctx, db.CreateCategoryParams{
			Slug:     slug,
			Name:     name,
			Position: position,
		})
		return err
	})
	if err != nil {
		return nil, err
	}
	cat := toCategory(created)
	return &cat, nil
}

func (s *Service) UpdateCategory(ctx context.Context, admin *User, id int64, name string, position *int64) (*Category, error) {
	if !admin.Admin() {
		return nil, ErrForbidden
	}
	name = cleanLine(name)
	if n := runeLen(name); n < 1 || n > maxCategoryNameLen {
		return nil, invalid("invalid_category", fmt.Sprintf("Category name must be between 1 and %d characters.", maxCategoryNameLen))
	}
	var updated db.Category
	err := s.store.Tx(ctx, func(q *db.Queries) error {
		cur, err := q.GetCategory(ctx, id)
		if isNoRows(err) {
			return ErrCategoryNotFound
		}
		if err != nil {
			return err
		}
		rows, err := q.ListCategories(ctx)
		if err != nil {
			return err
		}
		if categoryNameTaken(rows, name, id) {
			return ErrCategoryExists
		}
		pos := cur.Position
		if position != nil {
			pos = *position
		}
		updated, err = q.UpdateCategory(ctx, db.UpdateCategoryParams{
			Slug:     cur.Slug,
			Name:     name,
			Position: pos,
			ID:       id,
		})
		return err
	})
	if err != nil {
		return nil, err
	}
	cat := toCategory(updated)
	return &cat, nil
}

func (s *Service) DeleteCategory(ctx context.Context, admin *User, id int64) error {
	if !admin.Admin() {
		return ErrForbidden
	}
	return s.store.Tx(ctx, func(q *db.Queries) error {
		if _, err := q.GetCategory(ctx, id); isNoRows(err) {
			return ErrCategoryNotFound
		} else if err != nil {
			return err
		}
		return q.DeleteCategory(ctx, id)
	})
}
