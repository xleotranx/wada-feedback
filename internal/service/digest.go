package service

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"

	mailer "wada-feedback/internal/mail"
	"wada-feedback/internal/store"
	"wada-feedback/internal/store/db"
)

const (
	settingWeeklyDigest   = "weekly_digest"    // "1" = email admins a summary each week
	settingDigestLastSent = "digest_last_sent" // unix seconds of the last weekly run
	digestEvery           = 7 * 24 * time.Hour
	digestCheckEvery      = time.Hour
	digestTop             = 5
)

func (s *Service) weeklyDigestEnabled(ctx context.Context) bool {
	return s.settingsMap(ctx)[settingWeeklyDigest] == "1"
}

// RunDigests sends the weekly admin summary when one is due, checking hourly
// until ctx ends. It assumes a single server process per database.
func (s *Service) RunDigests(ctx context.Context) {
	t := time.NewTicker(digestCheckEvery)
	defer t.Stop()
	for {
		if n, err := s.SendDigestIfDue(ctx); err != nil {
			if ctx.Err() == nil {
				s.log.Error("weekly digest", "err", err)
			}
		} else if n > 0 {
			s.log.Info("weekly digest sent", "admins", n)
		}
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}

// SendDigestIfDue emails every subscribed admin when the digest is on and a
// week has passed since the last one. The first run after turning it on only
// starts the clock, so nobody gets a digest the minute they flip the switch.
func (s *Service) SendDigestIfDue(ctx context.Context) (int, error) {
	if !s.weeklyDigestEnabled(ctx) {
		return 0, nil
	}
	now := s.Now()
	last, _ := strconv.ParseInt(s.settingsMap(ctx)[settingDigestLastSent], 10, 64)
	if last > 0 && now.Sub(unix(last)) < digestEvery {
		return 0, nil
	}
	// Record the run before sending: a crash mid-send skips a week rather than repeating it.
	if err := s.store.UpsertSetting(ctx, db.UpsertSettingParams{Key: settingDigestLastSent, Value: strconv.FormatInt(now.Unix(), 10)}); err != nil {
		return 0, err
	}
	s.invalidateSettings()
	if last == 0 {
		return 0, nil
	}
	admins, err := s.store.ListAdmins(ctx)
	if err != nil {
		return 0, err
	}
	d, err := s.buildDigest(ctx)
	if err != nil {
		return 0, err
	}
	sent := 0
	for _, a := range admins {
		if a.NotifyStatus == 0 {
			continue
		}
		subject, body := digestEmail(parseLang(a.Lang), d, s.UnsubscribeURL(a.ID))
		if err := s.mail.Send(ctx, mailer.Message{To: a.Email, Subject: subject, Body: body}); err != nil {
			s.log.Error("send digest", "to", a.Email, "err", err)
			continue
		}
		sent++
	}
	return sent, nil
}

// SendDigestPreview emails this week's digest to the admin asking, right now.
func (s *Service) SendDigestPreview(ctx context.Context, admin *User) error {
	if !admin.Admin() {
		return ErrForbidden
	}
	d, err := s.buildDigest(ctx)
	if err != nil {
		return err
	}
	subject, body := digestEmail(parseLang(admin.Lang), d, s.UnsubscribeURL(admin.ID))
	return s.mail.Send(ctx, mailer.Message{To: admin.Email, Subject: subject, Body: body})
}

type digestData struct {
	site            string
	baseURL         string
	current, before store.ActivityCounts
	trending        []Post
	waiting         []Post
}

func (s *Service) buildDigest(ctx context.Context) (*digestData, error) {
	end := s.Now().Unix()
	week := int64(digestEvery / time.Second)
	cur, err := s.store.ActivityBetween(ctx, end-week, end+1)
	if err != nil {
		return nil, err
	}
	prev, err := s.store.ActivityBetween(ctx, end-2*week, end-week)
	if err != nil {
		return nil, err
	}
	trending, err := s.store.ListPosts(ctx, store.ListParams{
		Sort: "trending", TrendingSince: end - week,
		StatusKinds: []string{string(KindOpen), string(KindPlanned), string(KindInProgress)}, Limit: digestTop,
	})
	if err != nil {
		return nil, err
	}
	waiting, err := s.store.WaitingIdeas(ctx, 0, digestTop)
	if err != nil {
		return nil, err
	}
	return &digestData{
		site: s.SiteNameCtx(ctx), baseURL: s.opts.BaseURL,
		current: cur, before: prev,
		trending: fromSummaries(trending), waiting: fromSummaries(waiting),
	}, nil
}

func digestEmail(l lang, d *digestData, unsubscribe string) (subject, body string) {
	vi := l == langVI
	pick := func(en, v string) string {
		if vi {
			return v
		}
		return en
	}
	change := func(cur, prev int64) string {
		switch {
		case prev == 0 || cur == prev:
			return ""
		case cur > prev:
			return fmt.Sprintf(" (+%d)", cur-prev)
		default:
			return fmt.Sprintf(" (−%d)", prev-cur)
		}
	}
	postURL := func(p Post) string { return fmt.Sprintf("%s/p/%d-%s", d.baseURL, p.ID, p.Slug) }

	var b strings.Builder
	subject = fmt.Sprintf(pick("[%s] Your week: %d new ideas, %d votes", "[%s] Tuần qua: %d ý tưởng mới, %d bình chọn"),
		d.site, d.current.Ideas, d.current.Votes)
	fmt.Fprintf(&b, pick("Here is how %s did over the last 7 days.\n\n", "Tình hình %s trong 7 ngày qua.\n\n"), d.site)
	fmt.Fprintf(&b, pick("  New ideas:    %d%s\n", "  Ý tưởng mới:    %d%s\n"), d.current.Ideas, change(d.current.Ideas, d.before.Ideas))
	fmt.Fprintf(&b, pick("  Votes:        %d%s\n", "  Bình chọn:      %d%s\n"), d.current.Votes, change(d.current.Votes, d.before.Votes))
	fmt.Fprintf(&b, pick("  Comments:     %d%s\n", "  Bình luận:      %d%s\n"), d.current.Comments, change(d.current.Comments, d.before.Comments))
	fmt.Fprintf(&b, pick("  New members:  %d%s\n", "  Thành viên mới: %d%s\n"), d.current.Members, change(d.current.Members, d.before.Members))
	b.WriteString(pick("  (change vs the week before)\n", "  (so với tuần trước)\n"))

	if len(d.trending) > 0 {
		b.WriteString(pick("\nTrending this week\n", "\nNổi bật tuần này\n"))
		for _, p := range d.trending {
			fmt.Fprintf(&b, pick("- %s (%d votes)\n  %s\n", "- %s (%d bình chọn)\n  %s\n"), p.Title, p.Votes, postURL(p))
		}
	}
	if len(d.waiting) > 0 {
		b.WriteString(pick("\nWaiting longest for a reply\n", "\nChờ phản hồi lâu nhất\n"))
		for _, p := range d.waiting {
			fmt.Fprintf(&b, "- %s\n  %s\n", p.Title, postURL(p))
		}
	}
	fmt.Fprintf(&b, pick("\nMore in Insights: %s/admin/insights\n", "\nXem thêm tại Thống kê: %s/admin/insights\n"), d.baseURL)
	fmt.Fprintf(&b, pick("\nYou get this because the weekly summary is on in workspace settings. Unsubscribe from all emails: %s\n",
		"\nBạn nhận email này vì bản tóm tắt hàng tuần đang bật trong cài đặt. Huỷ nhận mọi email: %s\n"), unsubscribe)
	return subject, b.String()
}
