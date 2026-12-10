package service

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"

	mailer "wada-feedback/internal/mail"
	"wada-feedback/internal/store"
)

type lang string

const (
	langEN lang = "en"
	langVI lang = "vi"

	settingWeeklyDigest   = "weekly_digest"
	settingDigestLastSent = "digest_last_sent"
	digestEvery           = 7 * 24 * time.Hour
	digestCheckEvery      = time.Hour
	digestTop             = 5
)

func parseLang(s string) lang {
	if s == string(langVI) {
		return langVI
	}
	return langEN
}
func validLang(s string) bool { return s == string(langEN) || s == string(langVI) }
func pickLang(l lang, en, vi string) string {
	if l == langVI {
		return vi
	}
	return en
}

var statusLabels = map[StatusKind][2]string{
	KindOpen: {"Open", "Đang mở"}, KindPlanned: {"Planned", "Kế hoạch"}, KindInProgress: {"In progress", "Đang làm"}, KindDone: {"Done", "Hoàn thành"}, KindDeclined: {"Declined", "Từ chối"},
}

func statusLabel(l lang, k StatusKind) string {
	pair, ok := statusLabels[k]
	if !ok {
		pair = statusLabels[KindOpen]
	}
	return pickLang(l, pair[0], pair[1])
}

func signInEmail(l lang, site, link, code string) (string, string) {
	minutes := int(LoginTokenTTL / time.Minute)
	return fmt.Sprintf(pickLang(l, "Your %s sign-in code: %s", "Mã đăng nhập %s: %s"), site, code),
		fmt.Sprintf(pickLang(l,
			"Your sign-in code: %s\n\nOr click this link to sign in to %s:\n\n%s\n\nThe link and code work once, in the browser you asked from, and expire in %d minutes.\nIf you didn't ask for it, you can safely ignore this email.\n",
			"Mã đăng nhập của bạn: %s\n\nHoặc nhấn liên kết dưới đây để đăng nhập vào %s:\n\n%s\n\nLiên kết và mã chỉ dùng được một lần, trên trình duyệt bạn đã yêu cầu, và hết hạn sau %d phút.\nNếu bạn không yêu cầu, hãy bỏ qua email này.\n"),
			code, site, link, minutes)
}

func statusEmail(l lang, site, title string, kind StatusKind, statusName, response, link, unsubscribe string) (string, string) {
	label := statusName
	if label == "" {
		label = statusLabel(l, kind)
	}
	var intro string
	switch kind {
	case KindDone:
		intro = pickLang(l,
			"Great news: an idea you follow just shipped.\n\n\"%s\" is now: %s\n",
			"Tin vui: một ý tưởng bạn theo dõi vừa hoàn thành.\n\n\"%s\" hiện là: %s\n")
	case KindDeclined:
		intro = pickLang(l,
			"An update on an idea you follow.\n\n\"%s\" is now: %s\n",
			"Cập nhật về một ý tưởng bạn theo dõi.\n\n\"%s\" hiện là: %s\n")
	default:
		intro = pickLang(l,
			"There's an update on an idea you follow.\n\n\"%s\" is now: %s\n",
			"Có cập nhật mới cho một ý tưởng bạn theo dõi.\n\n\"%s\" hiện là: %s\n")
	}
	body := fmt.Sprintf(intro, title, label)
	if response != "" {
		body += fmt.Sprintf(pickLang(l, "\nThe %s team says:\n\n%s\n", "\nNhóm %s cho biết:\n\n%s\n"), site, response)
	}
	return fmt.Sprintf(pickLang(l, `Update: "%s" is now %s`, `Cập nhật: "%s" hiện là %s`), title, label),
		body + fmt.Sprintf(pickLang(l,
			"\nSee the idea: %s\n\nDon't want these emails? Unsubscribe: %s\n",
			"\nXem ý tưởng: %s\n\nKhông muốn nhận email này? Huỷ đăng ký: %s\n"), link, unsubscribe)
}

func responseEmail(l lang, site, title, response, link, unsubscribe string) (string, string) {
	return fmt.Sprintf(pickLang(l, `New update on "%s"`, `Cập nhật mới cho "%s"`), title),
		fmt.Sprintf(pickLang(l,
			"The %s team posted an update on \"%s\":\n\n%s\n\nSee the idea: %s\n\nDon't want these emails? Unsubscribe: %s\n",
			"Nhóm %s vừa đăng cập nhật cho \"%s\":\n\n%s\n\nXem ý tưởng: %s\n\nKhông muốn nhận email này? Huỷ đăng ký: %s\n"),
			site, title, response, link, unsubscribe)
}

func changelogEmail(l lang, site, title, response, changelogLink, postLink, unsubscribe string) (string, string) {
	return fmt.Sprintf(pickLang(l, `What's new: "%s"`, `Có gì mới: "%s"`), title),
		fmt.Sprintf(pickLang(l,
			"The %s team shipped \"%s\":\n\n%s\n\nWhat's new: %s\nSee the idea: %s\n\nDon't want these emails? Unsubscribe: %s\n",
			"Nhóm %s vừa ra mắt \"%s\":\n\n%s\n\nCó gì mới: %s\nXem ý tưởng: %s\n\nKhông muốn nhận email này? Huỷ đăng ký: %s\n"),
			site, title, response, changelogLink, postLink, unsubscribe)
}

func newPostAdminEmail(l lang, site, authorName, title, bodyText, link, unsubscribe string) (string, string) {
	extra := ""
	if bodyText != "" {
		extra = "\n" + bodyText + "\n"
	}
	return fmt.Sprintf(pickLang(l, `[%s] New feedback: "%s"`, `[%s] Ý tưởng mới: "%s"`), site, title),
		fmt.Sprintf(pickLang(l,
			"%s shared a new item on %s:\n\n\"%s\"\n%s\nView it here: %s\n\nDon't want these emails? Unsubscribe: %s\n",
			"%s vừa gửi một phản hồi mới trên %s:\n\n\"%s\"\n%s\nXem chi tiết: %s\n\nKhông muốn nhận email này? Huỷ đăng ký: %s\n"),
			authorName, site, title, extra, link, unsubscribe)
}

func newPostReceiptEmail(l lang, site, title, link string) (string, string) {
	return fmt.Sprintf(pickLang(l, `We got your idea: "%s"`, `Đã nhận ý tưởng: "%s"`), title),
		fmt.Sprintf(pickLang(l,
			"Thanks for sharing \"%s\" with %s.\n\nWe'll email you when it moves. You can follow it here: %s\n",
			"Cảm ơn bạn đã chia sẻ \"%s\" với %s.\n\nChúng tôi sẽ gửi email khi ý tưởng có cập nhật. Bạn có thể theo dõi tại: %s\n"),
			title, site, link)
}

func newCommentEmail(l lang, site, commenterName string, isAdmin bool, title, commentBody, link, unsubscribe string) (string, string) {
	roleNote := ""
	if isAdmin {
		roleNote = fmt.Sprintf(pickLang(l, " (%s team)", " (nhóm %s)"), site)
	}
	return fmt.Sprintf(pickLang(l, `New comment on "%s"`, `Bình luận mới trên "%s"`), title),
		fmt.Sprintf(pickLang(l,
			"%s%s commented on \"%s\":\n\n%s\n\nSee the discussion: %s\n\nDon't want these emails? Unsubscribe: %s\n",
			"%s%s đã bình luận về \"%s\":\n\n%s\n\nXem cuộc thảo luận: %s\n\nKhông muốn nhận email này? Huỷ đăng ký: %s\n"),
			commenterName, roleNote, title, commentBody, link, unsubscribe)
}

func (s *Service) weeklyDigestEnabled(ctx context.Context) bool { return s.settingsMap(ctx)[settingWeeklyDigest] == "1" }

func (s *Service) RunDigests(ctx context.Context) {
	t := time.NewTicker(digestCheckEvery)
	defer t.Stop()
	for {
		if n, err := s.SendDigestIfDue(ctx); err != nil && ctx.Err() == nil {
			s.log.Error("weekly digest", "err", err)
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

func (s *Service) SendDigestIfDue(ctx context.Context) (int, error) {
	if !s.weeklyDigestEnabled(ctx) {
		return 0, nil
	}
	now := s.Now()
	last, _ := strconv.ParseInt(s.settingsMap(ctx)[settingDigestLastSent], 10, 64)
	if last > 0 && now.Sub(unix(last)) < digestEvery {
		return 0, nil
	}
	if err := s.store.UpsertSetting(ctx, settingDigestLastSent, strconv.FormatInt(now.Unix(), 10)); err != nil {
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

func (s *Service) SendDigestPreview(ctx context.Context, admin *User) error {
	if err := requireAdmin(admin); err != nil {
		return err
	}
	d, err := s.buildDigest(ctx)
	if err != nil {
		return err
	}
	subject, body := digestEmail(parseLang(admin.Lang), d, s.UnsubscribeURL(admin.ID))
	return s.mail.Send(ctx, mailer.Message{To: admin.Email, Subject: subject, Body: body})
}

type digestData struct {
	site, baseURL   string
	current, before store.ActivityCounts
	trending, waiting []Post
}

func (s *Service) buildDigest(ctx context.Context) (*digestData, error) {
	end, week := s.Now().Unix(), int64(digestEvery/time.Second)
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
		current: cur, before: prev, trending: fromSummaries(trending), waiting: fromSummaries(waiting),
	}, nil
}

func digestEmail(l lang, d *digestData, unsubscribe string) (string, string) {
	p := func(en, vi string) string { return pickLang(l, en, vi) }
	change := func(cur, prev int64) string {
		if prev == 0 || cur == prev {
			return ""
		}
		if cur > prev {
			return fmt.Sprintf(" (+%d)", cur-prev)
		}
		return fmt.Sprintf(" (−%d)", prev-cur)
	}
	postURL := func(post Post) string { return fmt.Sprintf("%s/p/%d-%s", d.baseURL, post.ID, post.Slug) }

	var b strings.Builder
	subject := fmt.Sprintf(p("[%s] Your week: %d new ideas, %d votes", "[%s] Tuần qua: %d ý tưởng mới, %d bình chọn"), d.site, d.current.Ideas, d.current.Votes)
	fmt.Fprintf(&b, p("Here is how %s did over the last 7 days.\n\n", "Tình hình %s trong 7 ngày qua.\n\n"), d.site)
	fmt.Fprintf(&b, p("  New ideas:    %d%s\n", "  Ý tưởng mới:    %d%s\n"), d.current.Ideas, change(d.current.Ideas, d.before.Ideas))
	fmt.Fprintf(&b, p("  Votes:        %d%s\n", "  Bình chọn:      %d%s\n"), d.current.Votes, change(d.current.Votes, d.before.Votes))
	fmt.Fprintf(&b, p("  Comments:     %d%s\n", "  Bình luận:      %d%s\n"), d.current.Comments, change(d.current.Comments, d.before.Comments))
	fmt.Fprintf(&b, p("  New members:  %d%s\n", "  Thành viên mới: %d%s\n"), d.current.Members, change(d.current.Members, d.before.Members))
	b.WriteString(p("  (change vs the week before)\n", "  (so với tuần trước)\n"))
	if len(d.trending) > 0 {
		b.WriteString(p("\nTrending this week\n", "\nNổi bật tuần này\n"))
		for _, post := range d.trending {
			fmt.Fprintf(&b, p("- %s (%d votes)\n  %s\n", "- %s (%d bình chọn)\n  %s\n"), post.Title, post.Votes, postURL(post))
		}
	}
	if len(d.waiting) > 0 {
		b.WriteString(p("\nWaiting longest for a reply\n", "\nChờ phản hồi lâu nhất\n"))
		for _, post := range d.waiting {
			fmt.Fprintf(&b, "- %s\n  %s\n", post.Title, postURL(post))
		}
	}
	fmt.Fprintf(&b, p("\nMore in Insights: %s/admin/insights\n", "\nXem thêm tại Thống kê: %s/admin/insights\n"), d.baseURL)
	fmt.Fprintf(&b, p("\nYou get this because the weekly summary is on in workspace settings. Unsubscribe from all emails: %s\n",
		"\nBạn nhận email này vì bản tóm tắt hàng tuần đang bật trong cài đặt. Huỷ nhận mọi email: %s\n"), unsubscribe)
	return subject, b.String()
}
