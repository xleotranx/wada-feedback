package service

import (
	"context"
	"strconv"
	"strings"
	"unicode/utf8"
)

// PageMeta is what link previews (Slack, Zalo, iMessage…) and search engines
// read from the HTML before any JavaScript runs.
type PageMeta struct {
	Title       string
	Description string
	URL         string
	Type        string // "website" or "article"
	NoIndex     bool   // private workspace: keep it out of search engines
}

const metaDescriptionMax = 200

// stageLabel names the built-in stages in previews (the UI translates them).
var stageLabel = map[StatusKind]string{
	KindOpen: "Open", KindPlanned: "Planned", KindInProgress: "In progress", KindDone: "Done", KindDeclined: "Declined",
}

// PageMetaFor describes a client route. A private workspace never reveals idea
// titles to an unauthenticated crawler: it gets the site name only.
func (s *Service) PageMetaFor(ctx context.Context, path string) PageMeta {
	site := s.SiteNameCtx(ctx)
	m := s.settingsMap(ctx)
	lead := strings.TrimSpace(m[settingHeroLead])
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
		meta.Title = "Roadmap · " + site
		meta.Description = "What " + site + " has planned, is working on, and recently shipped."
	case path == "/changelog":
		meta.Title = "What's new · " + site
		meta.Description = "Recent updates from " + site + ", and the ideas behind them."
	case strings.HasPrefix(path, "/p/"):
		id := leadingInt(strings.TrimPrefix(path, "/p/"))
		if id <= 0 {
			break
		}
		p, err := s.GetPost(ctx, nil, id)
		if err != nil {
			break
		}
		meta.Type = "article"
		meta.Title = p.Title + " · " + site
		desc := strings.TrimSpace(p.Response)
		if desc == "" {
			desc = strings.TrimSpace(p.Body)
		}
		status := p.StatusName
		if status == "" {
			status = stageLabel[p.StatusKind] // built-in statuses have no stored name
		}
		if status == "" {
			status = string(p.Status)
		}
		votes := strconv.FormatInt(p.Votes, 10) + " votes"
		if p.Votes == 1 {
			votes = "1 vote"
		}
		prefix := status + " · " + votes
		if desc != "" {
			meta.Description = prefix + " — " + truncate(flatten(desc), metaDescriptionMax)
		} else {
			meta.Description = prefix
		}
	case path == "/new":
		meta.Title = "Share an idea · " + site
	}
	return meta
}

func leadingInt(s string) int64 {
	end := 0
	for end < len(s) && s[end] >= '0' && s[end] <= '9' {
		end++
	}
	n, err := strconv.ParseInt(s[:end], 10, 64)
	if err != nil {
		return 0
	}
	return n
}

// flatten turns Markdown into one plain line: previews show no syntax.
func flatten(md string) string {
	r := strings.NewReplacer("**", "", "__", "", "`", "", "#", "", "> ", "", "*", "")
	return strings.Join(strings.Fields(r.Replace(md)), " ")
}

func truncate(s string, max int) string {
	if utf8.RuneCountInString(s) <= max {
		return s
	}
	runes := []rune(s)
	cut := strings.TrimRight(string(runes[:max]), " .,;:")
	if i := strings.LastIndexByte(cut, ' '); i > max/2 {
		cut = cut[:i]
	}
	return cut + "…"
}

// SitemapEntry is one URL in sitemap.xml.
type SitemapEntry struct {
	Loc     string
	LastMod string // YYYY-MM-DD, empty for static pages
}

const sitemapLimit = 5000

// Sitemap lists the public pages and ideas. A private workspace has none.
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
		out = append(out, SitemapEntry{
			Loc:     base + "/p/" + strconv.FormatInt(p.ID, 10) + "-" + Slug(p.Title),
			LastMod: unix(p.UpdatedAt).Format("2006-01-02"),
		})
	}
	return out, nil
}

// RobotsTxt allows crawling of a public board and points at the sitemap;
// a private workspace asks every crawler to stay out.
func (s *Service) RobotsTxt(ctx context.Context) string {
	if s.IsPrivateBoard(ctx) {
		return "User-agent: *\nDisallow: /\n"
	}
	return "User-agent: *\nDisallow: /api/\nDisallow: /admin\nDisallow: /embed\nDisallow: /signin\nDisallow: /settings\nDisallow: /notifications\n\nSitemap: " +
		s.opts.BaseURL + "/sitemap.xml\n"
}
