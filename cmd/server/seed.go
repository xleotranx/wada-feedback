package main

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"strings"
	"time"

	"wada-feedback/internal/store"
	"wada-feedback/internal/store/db"
)

// seed fills an empty database with demo data: `go run ./cmd/server seed`.
func seed(ctx context.Context, st *store.Store) error {
	env := strings.ToLower(strings.TrimSpace(os.Getenv("ENV")))
	if env == "" {
		env = "dev"
	}
	return seedEnv(ctx, st, env)
}

// seedEnv carries the already-normalized environment from config.Load.
func seedEnv(ctx context.Context, st *store.Store, env string) error {
	if env == "prod" {
		return errors.New("refusing to seed demo data when ENV=prod")
	}
	var n int
	if err := st.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM posts`).Scan(&n); err != nil {
		return err
	}
	if n > 0 {
		fmt.Println("database already has posts; skipping seed")
		return nil
	}
	names := []string{"Lan", "Minh", "Huy", "Thao", "Alex", "Sam"}
	posts := []struct {
		title, body, status, response string
		votes                         int
		comments                      []string
	}{
		{"Dark mode for the mobile app", "Working night shifts, the bright screen hurts my eyes. A dark theme would help a lot.", "planned", "We're starting on this in Q1!", 6, []string{"Would love this for night shifts.", "Yes please, and follow the system setting."}},
		{"Export invoices to CSV", "I need to send invoices to my accountant every month. A CSV export would save me an hour.", "open", "", 4, []string{"Excel format would be even better."}},
		{"Remember my last used filters", "Every time I open the reports page I have to pick the same filters again.", "in_progress", "Being built now; expect it in the next release.", 5, nil},
		{"Two-factor authentication", "For peace of mind, please add 2FA with an authenticator app.", "done", "Shipped! Turn it on in Settings → Security.", 3, []string{"Thank you, works great."}},
		{"Weekly summary email", "A short Monday email with what changed last week.", "open", "", 2, nil},
		{"Integration with Zalo", "Most of our customers use Zalo; notifications there would be great.", "open", "", 3, []string{"Same for us."}},
		{"Bring back the old dashboard", "", "declined", "Thanks for the feedback. We're keeping the new dashboard, but we've added a compact view based on your comments.", 1, nil},
		{"Keyboard shortcuts for common actions", "Power users would love shortcuts like N for new and / for search.", "open", "", 1, nil},
	}
	// One transaction so a failure halfway leaves no demo users or posts behind.
	err := st.Tx(ctx, func(q *db.Queries) error {
		users := make([]int64, len(names))
		for i, name := range names {
			email := fmt.Sprintf("demo%d@example.com", i+1)
			u, err := q.GetUserByEmail(ctx, email)
			if errors.Is(err, sql.ErrNoRows) {
				u, err = q.CreateUser(ctx, db.CreateUserParams{Email: email, Role: "member", Lang: "en"})
				if err != nil {
					return err
				}
			} else if err != nil {
				return err
			}
			if u.Name == "" {
				if u, err = q.UpdateUserName(ctx, db.UpdateUserNameParams{Name: name, ID: u.ID}); err != nil {
					return err
				}
			}
			users[i] = u.ID
		}
		cats, err := q.ListCategories(ctx)
		if err != nil {
			return err
		}
		statuses, err := q.ListStatuses(ctx)
		if err != nil {
			return err
		}
		statusKey := map[string]string{}
		for _, s := range statuses {
			if _, ok := statusKey[s.Kind]; !ok {
				statusKey[s.Kind] = s.Slug
			}
		}
		var ideaCatID sql.NullInt64
		if len(cats) > 0 {
			ideaCatID = sql.NullInt64{Int64: cats[0].ID, Valid: true}
		}
		now := time.Now()
		for i, p := range posts {
			author := users[i%len(users)]
			key := statusKey[p.status]
			if key == "" {
				key = p.status
			}
			createdAt := now.Add(-time.Duration(len(posts)-i) * 24 * time.Hour).Unix()
			id, err := q.ImportPost(ctx, db.ImportPostParams{
				AuthorID: author, CategoryID: ideaCatID,
				Title: p.title, Body: p.body,
				Status: p.status, StatusKey: sql.NullString{String: key, Valid: true},
				Response: p.response, VoteCount: int64(p.votes),
				CreatedAt: createdAt, UpdatedAt: createdAt,
			})
			if err != nil {
				return err
			}
			for v := 0; v < p.votes && v < len(users); v++ {
				if _, err := q.InsertVote(ctx, db.InsertVoteParams{PostID: id, UserID: users[(i+v)%len(users)]}); err != nil {
					return err
				}
			}
			// Spread comments across the days after the post, never past "now",
			// so the demo doesn't show every reply as "just now".
			for j, c := range p.comments {
				at := createdAt + int64(j+1)*int64((7*time.Hour)/time.Second)
				if at > now.Unix() {
					at = now.Unix()
				}
				if _, err := q.ImportComment(ctx, db.ImportCommentParams{PostID: id, AuthorID: users[(i+j+1)%len(users)], Body: c, CreatedAt: at}); err != nil {
					return err
				}
			}
			// Shipped ideas with a response appear on "What's new", like a real board.
			if p.status == "done" && p.response != "" {
				if err := q.PublishPostChangelog(ctx, db.PublishPostChangelogParams{ChangelogPublishedAt: sql.NullInt64{Int64: createdAt + 86400, Valid: true}, ID: id}); err != nil {
					return err
				}
			}
			if len(p.comments) > 0 {
				if err := q.AddCommentCount(ctx, db.AddCommentCountParams{Delta: int64(len(p.comments)), ID: id}); err != nil {
					return err
				}
			}
		}
		return nil
	})
	if err != nil {
		return err
	}
	fmt.Printf("seeded %d users and %d posts\n", len(names), len(posts))
	return nil
}
