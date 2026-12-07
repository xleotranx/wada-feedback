package service

import (
	"context"
	"encoding/csv"
	"io"
	"strconv"
	"strings"
	"time"
)

// The export uses the import's column names, so a file round-trips into
// another instance (Settings → Import) without any mapping.
var (
	exportIdeaHeader    = []string{"title", "body", "status", "category", "votes", "author_email", "author_name", "response", "created_at", "url"}
	exportCommentHeader = []string{"post_title", "body", "author_email", "author_name", "created_at"}
)

// ExportCSV writes "ideas" or "comments" as CSV. Admins only.
func (s *Service) ExportCSV(ctx context.Context, admin *User, kind string, w io.Writer) error {
	if !admin.Admin() {
		return ErrForbidden
	}
	cw := csv.NewWriter(w)
	switch kind {
	case "ideas":
		rows, err := s.store.ExportIdeas(ctx)
		if err != nil {
			return err
		}
		if err := cw.Write(exportIdeaHeader); err != nil {
			return err
		}
		for _, r := range rows {
			url := s.opts.BaseURL + "/p/" + strconv.FormatInt(r.ID, 10) + "-" + Slug(r.Title)
			if err := cw.Write(safeCells(r.Title, r.Body, r.Status, r.Category, strconv.FormatInt(r.VoteCount, 10),
				r.AuthorEmail, r.AuthorName, r.Response, exportTime(r.CreatedAt), url)); err != nil {
				return err
			}
		}
	case "comments":
		rows, err := s.store.ExportComments(ctx)
		if err != nil {
			return err
		}
		if err := cw.Write(exportCommentHeader); err != nil {
			return err
		}
		for _, r := range rows {
			if err := cw.Write(safeCells(r.PostTitle, r.Body, r.AuthorEmail, r.AuthorName, exportTime(r.CreatedAt))); err != nil {
				return err
			}
		}
	default:
		return invalid("invalid_export", "Export ideas or comments.")
	}
	cw.Flush()
	return cw.Error()
}

func exportTime(t int64) string { return time.Unix(t, 0).UTC().Format(time.RFC3339) }

// safeCells neutralizes spreadsheet formulas: a user-written cell starting
// with = + - @ would run as a formula when the CSV is opened in Excel.
func safeCells(cells ...string) []string {
	for i, c := range cells {
		if c == "" || !strings.ContainsRune("=+-@\t\r", rune(c[0])) {
			continue
		}
		if _, err := strconv.ParseFloat(c, 64); err == nil {
			continue // a plain negative number is data, not a formula
		}
		cells[i] = "'" + c
	}
	return cells
}
