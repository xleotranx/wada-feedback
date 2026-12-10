package service

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	mailer "wada-feedback/internal/mail"
	"wada-feedback/internal/store"
	"wada-feedback/internal/webhook"
)

const (
	triageLimit          = 25
	staleAfter           = 14 * 24 * time.Hour
	maxBulkIDs           = 100
	insightsPeriod       = 30 * 24 * time.Hour
	insightsWeeks        = 12
	insightsTop          = 5
	deliveriesQueueLimit = 50
	metaDescriptionMax   = 200
	sitemapLimit         = 5000
)

type TriageBucket struct {
	Count int64  `json:"count"`
	Posts []Post `json:"posts"`
	Next  string `json:"next,omitempty"`
}

type TriagePage struct {
	New        TriageBucket `json:"new"`
	NeedsReply TriageBucket `json:"needsReply"`
	Stale      TriageBucket `json:"stale"`
	Ready      TriageBucket `json:"ready"`
}

type TriageQuery struct{ New, NeedsReply, Stale, Ready string }

func parseTriageCursor(bucket, raw string) (*store.TriageCursor, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil, nil
	}
	parts := strings.Split(raw, ":")
	if len(parts) != 3 || parts[0] != bucket {
		return nil, invalid("invalid_cursor", "Invalid triage cursor.")
	}
	updatedAt, err1 := strconv.ParseInt(parts[1], 10, 64)
	id, err2 := strconv.ParseInt(parts[2], 10, 64)
	if err1 != nil || updatedAt < 0 || err2 != nil || id <= 0 {
		return nil, invalid("invalid_cursor", "Invalid triage cursor.")
	}
	return &store.TriageCursor{ID: id, UpdatedAt: updatedAt}, nil
}

func encodeTriageCursor(bucket string, cursor *store.TriageCursor) string {
	if cursor == nil {
		return ""
	}
	return fmt.Sprintf("%s:%d:%d", bucket, cursor.UpdatedAt, cursor.ID)
}

func (s *Service) TriagePage(ctx context.Context, admin *User, q TriageQuery) (*TriagePage, error) {
	if err := requireAdmin(admin); err != nil {
		return nil, err
	}
	var newC, replyC, staleC, readyC *store.TriageCursor
	for _, spec := range []struct {
		name, raw string
		dst       **store.TriageCursor
	}{
		{"new", q.New, &newC}, {"needsReply", q.NeedsReply, &replyC}, {"stale", q.Stale, &staleC}, {"ready", q.Ready, &readyC},
	} {
		c, err := parseTriageCursor(spec.name, spec.raw)
		if err != nil {
			return nil, err
		}
		*spec.dst = c
	}
	staleBefore := s.Now().Add(-staleAfter).Unix()
	key := fmt.Sprintf("triage:%d:%d:%s:%s:%s:%s", admin.ID, staleBefore, q.New, q.NeedsReply, q.Stale, q.Ready)
	return cachedGet(s, key, func() (*TriagePage, error) {
		tr, err := s.store.Triage(ctx, store.TriageParams{
			ViewerID: admin.ID, StaleBefore: staleBefore, Limit: triageLimit,
			NewAfter: newC, NeedsReplyAfter: replyC, StaleAfter: staleC, ReadyAfter: readyC,
		})
		if err != nil {
			return nil, err
		}
		return &TriagePage{
			New:        TriageBucket{Count: tr.NewCount, Posts: fromSummaries(tr.New), Next: encodeTriageCursor("new", tr.NewNext)},
			NeedsReply: TriageBucket{Count: tr.NeedsReplyCount, Posts: fromSummaries(tr.NeedsReply), Next: encodeTriageCursor("needsReply", tr.NeedsReplyNext)},
			Stale:      TriageBucket{Count: tr.StaleCount, Posts: fromSummaries(tr.Stale), Next: encodeTriageCursor("stale", tr.StaleNext)},
			Ready:      TriageBucket{Count: tr.ReadyCount, Posts: fromSummaries(tr.Ready), Next: encodeTriageCursor("ready", tr.ReadyNext)},
		}, nil
	})
}

func (s *Service) TriageOne(ctx context.Context, admin *User, bucket, cursor string) (*TriageBucket, error) {
	if err := requireAdmin(admin); err != nil {
		return nil, err
	}
	if bucket != "new" && bucket != "needsReply" && bucket != "stale" && bucket != "ready" {
		return nil, invalid("invalid_bucket", "Unknown triage bucket.")
	}
	c, err := parseTriageCursor(bucket, cursor)
	if err != nil {
		return nil, err
	}
	posts, count, next, err := s.store.TriageBucket(ctx, bucket, admin.ID, s.Now().Add(-staleAfter).Unix(), triageLimit, c)
	if err != nil {
		return nil, err
	}
	return &TriageBucket{Count: count, Posts: fromSummaries(posts), Next: encodeTriageCursor(bucket, next)}, nil
}

type BulkStatusResult struct {
	Updated  []int64 `json:"updated"`
	Failed   []int64 `json:"failed"`
	Notified int     `json:"notified"`
}

func (s *Service) BulkSetStatus(ctx context.Context, admin *User, ids []int64, status Status) (*BulkStatusResult, error) {
	if err := requireAdmin(admin); err != nil {
		return nil, err
	}
	ids = dedupeIDs(ids)
	if len(ids) == 0 {
		return nil, invalid("invalid_ids", "Choose at least one idea.")
	}
	if len(ids) > maxBulkIDs {
		return nil, invalid("invalid_ids", fmt.Sprintf("Choose at most %d ideas at a time.", maxBulkIDs))
	}
	if _, err := s.store.GetStatus(ctx, string(status)); isNoRows(err) {
		return nil, invalid("invalid_status", "Unknown status.")
	} else if err != nil {
		return nil, err
	}
	res := &BulkStatusResult{Updated: []int64{}, Failed: []int64{}}
	for _, id := range ids {
		p, err := s.GetPost(ctx, admin, id)
		if err == nil {
			var rep NotifyReport
			_, rep, err = s.UpdateStatus(ctx, admin, id, StatusUpdate{Status: status, Response: p.Response})
			res.Notified += rep.Notified
		}
		if err != nil {
			s.log.Warn("bulk status: idea skipped", "post_id", id, "err", err)
			res.Failed = append(res.Failed, id)
			continue
		}
		res.Updated = append(res.Updated, id)
	}
	return res, nil
}

type InsightCounts struct {
	Ideas    int64 `json:"ideas"`
	Votes    int64 `json:"votes"`
	Comments int64 `json:"comments"`
	Members  int64 `json:"members"`
}

type Insights struct {
	Current             InsightCounts `json:"current"`
	Previous            InsightCounts `json:"previous"`
	WeekStarts          []time.Time   `json:"weekStarts"`
	WeeklyVotes         []int64       `json:"weeklyVotes"`
	WeeklyIdeas         []int64       `json:"weeklyIdeas"`
	TopOpen             []Post        `json:"topOpen"`
	Waiting             []Post        `json:"waiting"`
	ResponseMedianHours float64       `json:"responseMedianHours"`
	ResponseSamples     int           `json:"responseSamples"`
	ShipMedianDays      float64       `json:"shipMedianDays"`
	ShipSamples         int           `json:"shipSamples"`
}

func (s *Service) Insights(ctx context.Context, admin *User) (*Insights, error) {
	if err := requireAdmin(admin); err != nil {
		return nil, err
	}
	end := s.Now().Unix()
	return cachedGet(s, fmt.Sprintf("ins:%d:%d", admin.ID, end/60), func() (*Insights, error) {
		period := int64(insightsPeriod / time.Second)
		cur, err := s.store.ActivityBetween(ctx, end-period, end+1)
		if err != nil {
			return nil, err
		}
		prev, err := s.store.ActivityBetween(ctx, end-2*period, end-period)
		if err != nil {
			return nil, err
		}
		votes, ideas, err := s.store.WeeklyActivity(ctx, end+1, insightsWeeks)
		if err != nil {
			return nil, err
		}
		starts := make([]time.Time, insightsWeeks)
		for i := range starts {
			starts[i] = unix(end + 1 - int64(insightsWeeks-i)*7*86400)
		}
		top, err := s.store.ListPosts(ctx, store.ListParams{Sort: "top", StatusKinds: []string{string(KindOpen)}, Limit: insightsTop, ViewerID: admin.ID})
		if err != nil {
			return nil, err
		}
		waiting, err := s.store.WaitingIdeas(ctx, admin.ID, insightsTop)
		if err != nil {
			return nil, err
		}
		responseDurations, err := s.store.FirstResponseDurations(ctx)
		if err != nil {
			return nil, err
		}
		shipDurations, err := s.store.ShipDurations(ctx)
		if err != nil {
			return nil, err
		}
		return &Insights{
			Current: InsightCounts(cur), Previous: InsightCounts(prev), WeekStarts: starts,
			WeeklyVotes: votes, WeeklyIdeas: ideas, TopOpen: fromSummaries(top), Waiting: fromSummaries(waiting),
			ResponseMedianHours: medianSeconds(responseDurations) / 3600,
			ResponseSamples:     len(responseDurations),
			ShipMedianDays:      medianSeconds(shipDurations) / 86400,
			ShipSamples:         len(shipDurations),
		}, nil
	})
}

type Deliveries struct {
	MailQueue      []mailer.Queued    `json:"mailQueue"`
	MailRecent     []mailer.Attempt   `json:"mailRecent"`
	Webhooks       []webhook.Delivery `json:"webhooks"`
	MailTracked    bool               `json:"mailTracked"`
	WebhookTracked bool               `json:"webhookTracked"`
}

type mailLog interface {
	Recent() []mailer.Attempt
	Queue(ctx context.Context, limit int) ([]mailer.Queued, error)
	RetryNow(ctx context.Context) (int64, error)
}

func (s *Service) Deliveries(ctx context.Context, admin *User) (*Deliveries, error) {
	if err := requireAdmin(admin); err != nil {
		return nil, err
	}
	out := &Deliveries{MailQueue: []mailer.Queued{}, MailRecent: []mailer.Attempt{}, Webhooks: []webhook.Delivery{}}
	if ml, ok := s.mail.(mailLog); ok {
		q, err := ml.Queue(ctx, deliveriesQueueLimit)
		if err != nil {
			return nil, err
		}
		if q != nil {
			out.MailQueue = q
		}
		out.MailRecent, out.MailTracked = ml.Recent(), true
	}
	if wl, ok := s.opts.Webhook.(interface{ Recent() []webhook.Delivery }); ok {
		out.Webhooks, out.WebhookTracked = wl.Recent(), true
	}
	return out, nil
}

func (s *Service) RetryMail(ctx context.Context, admin *User) (int64, error) {
	if err := requireAdmin(admin); err != nil {
		return 0, err
	}
	if ml, ok := s.mail.(mailLog); ok {
		return ml.RetryNow(ctx)
	}
	return 0, nil
}

type PageMeta struct {
	Title, Description, URL, Type string
	NoIndex                       bool
}

var stageLabel = map[StatusKind]string{KindOpen: "Open", KindPlanned: "Planned", KindInProgress: "In progress", KindDone: "Done", KindDeclined: "Declined"}

func (s *Service) PageMetaFor(ctx context.Context, path string) PageMeta {
	site := s.SiteNameCtx(ctx)
	lead := strings.TrimSpace(s.settingsMap(ctx)[settingHeroLead])
	if lead == "" {
		lead = "Share an idea or vote on what matters to you."
	}
	meta := PageMeta{Title: site, Description: lead, URL: s.opts.BaseURL + path, Type: "website"}
	if s.IsPrivateBoard(ctx) {
		meta.NoIndex = true
		return meta
	}
	switch {
	case path == "/roadmap":
		meta.Title, meta.Description = "Roadmap · "+site, "What "+site+" has planned, is working on, and recently shipped."
	case path == "/changelog":
		meta.Title, meta.Description = "What's new · "+site, "Recent updates from "+site+", and the ideas behind them."
	case path == "/new":
		meta.Title = "Share an idea · " + site
	case strings.HasPrefix(path, "/p/"):
		if id := leadingInt(strings.TrimPrefix(path, "/p/")); id > 0 {
			if p, err := s.GetPost(ctx, nil, id); err == nil {
				meta.Type, meta.Title = "article", p.Title+" · "+site
				desc := strings.TrimSpace(p.Response)
				if desc == "" {
					desc = strings.TrimSpace(p.Body)
				}
				status := p.StatusName
				if status == "" {
					status = stageLabel[p.StatusKind]
				}
				if status == "" {
					status = string(p.Status)
				}
				votes := strconv.FormatInt(p.Votes, 10) + " votes"
				if p.Votes == 1 {
					votes = "1 vote"
				}
				meta.Description = status + " · " + votes
				if desc != "" {
					meta.Description += " — " + truncate(flatten(desc), metaDescriptionMax)
				}
			}
		}
	}
	return meta
}

func leadingInt(s string) int64 {
	end := 0
	for end < len(s) && s[end] >= '0' && s[end] <= '9' {
		end++
	}
	n, _ := strconv.ParseInt(s[:end], 10, 64)
	return n
}

func flatten(md string) string {
	return strings.Join(strings.Fields(strings.NewReplacer("**", "", "__", "", "`", "", "#", "", "> ", "", "*", "").Replace(md)), " ")
}

func truncate(s string, max int) string {
	if utf8.RuneCountInString(s) <= max {
		return s
	}
	cut := strings.TrimRight(string([]rune(s)[:max]), " .,;:")
	if i := strings.LastIndexByte(cut, ' '); i > max/2 {
		cut = cut[:i]
	}
	return cut + "…"
}

type SitemapEntry struct{ Loc, LastMod string }

func (s *Service) Sitemap(ctx context.Context) ([]SitemapEntry, error) {
	if s.IsPrivateBoard(ctx) {
		return nil, ErrUnauthorized
	}
	base := s.opts.BaseURL
	out := []SitemapEntry{{Loc: base + "/"}, {Loc: base + "/roadmap"}, {Loc: base + "/changelog"}}
	posts, err := s.store.SitemapPosts(ctx, sitemapLimit)
	if err != nil {
		return nil, err
	}
	for _, p := range posts {
		out = append(out, SitemapEntry{Loc: base + "/p/" + strconv.FormatInt(p.ID, 10) + "-" + Slug(p.Title), LastMod: unix(p.UpdatedAt).Format("2006-01-02")})
	}
	return out, nil
}

func (s *Service) RobotsTxt(ctx context.Context) string {
	if s.IsPrivateBoard(ctx) {
		return "User-agent: *\nDisallow: /\n"
	}
	return "User-agent: *\nDisallow: /api/\nDisallow: /admin\nDisallow: /embed\nDisallow: /signin\nDisallow: /settings\nDisallow: /notifications\n\nSitemap: " + s.opts.BaseURL + "/sitemap.xml\n"
}
