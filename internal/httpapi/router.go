// Package httpapi is the HTTP layer: decode, validate input shape, call the service, encode.
package httpapi

import (
	"context"
	"database/sql"
	"io/fs"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/go-chi/httprate"

	"wada-feedback/internal/service"
)

type Handler struct {
	svc          *service.Service
	db           *sql.DB
	log          *slog.Logger
	secureCookie bool
	cache        respCache
}

type Options struct {
	Service      *service.Service
	DB           *sql.DB
	Log          *slog.Logger
	SecureCookie bool
	Static       fs.FS
	RateLimit    bool
	TrustProxy   bool
}

func (h *Handler) tryServeFastPublicGET(w http.ResponseWriter, r *http.Request) bool {
	if r.Method != http.MethodGet || len(r.Header["Authorization"]) > 0 || len(r.Header["Cookie"]) > 0 {
		return false
	}
	p := r.URL.Path
	if strings.Contains(p, "//") || strings.Contains(p, "/.") {
		return false
	}
	var key string
	switch p {
	case "/api/posts":
		q := r.URL.RawQuery
		if strings.Contains(q, "sort=trending") {
			return false
		}
		key = "posts?" + q
	case "/api/roadmap":
		key = "roadmap"
	case "/api/changelog":
		key = "changelog"
	case "/api/categories":
		key = "categories"
	case "/api/statuses":
		key = "statuses"
	default:
		return false
	}
	if h.svc.IsPrivateBoard(r.Context()) {
		return false
	}
	b, ok := h.cache.get(h.svc.CacheGen(), key)
	if !ok {
		return false
	}
	hd := w.Header()
	hd["X-Content-Type-Options"] = hdrNoSniff
	hd["Referrer-Policy"] = hdrReferrer
	if h.secureCookie {
		hd["Strict-Transport-Security"] = hdrHSTS
	}
	hd["Content-Security-Policy"] = hdrCSPDefault
	hd["X-Frame-Options"] = hdrFrameDeny
	hd["Cache-Control"] = hdrNoStore
	hd["Content-Type"] = hdrJSON
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(b)
	return true
}

func NewRouter(o Options) http.Handler {
	h := &Handler{svc: o.Service, db: o.DB, log: o.Log, secureCookie: o.SecureCookie}
	limit := func(n int, per time.Duration) func(http.Handler) http.Handler {
		if !o.RateLimit {
			return func(next http.Handler) http.Handler { return next }
		}
		return httprate.Limit(n, per,
			httprate.WithKeyFuncs(httprate.KeyByIP),
			httprate.WithLimitHandler(func(w http.ResponseWriter, r *http.Request) {
				writeError(w, http.StatusTooManyRequests, "rate_limited", "Too many requests. Please wait a moment and try again.")
			}),
		)
	}

	r := chi.NewRouter()
	if o.Log != nil && o.Log.Enabled(context.Background(), slog.LevelInfo) {
		r.Use(middleware.RequestID)
	}
	if o.TrustProxy {
		r.Use(trustedRealIP)
	}
	r.Use(requestLogger(o.Log), h.recoverer, fastCleanPath, h.securityHeaders)
	r.MethodNotAllowed(func(w http.ResponseWriter, r *http.Request) {
		writeError(w, http.StatusMethodNotAllowed, "method_not_allowed", "Method not allowed.")
	})

	r.Get("/healthz", h.Health)
	r.Head("/healthz", h.Health)
	r.Get("/widget.js", h.WidgetJS)
	r.Head("/widget.js", h.WidgetJS)
	r.Get("/robots.txt", h.RobotsTxt)
	r.Get("/sitemap.xml", h.Sitemap)

	r.Route("/api", func(r chi.Router) {
		r.Use(noStore, limit(120, time.Minute), h.LoadSession)

		r.Group(func(r chi.Router) {
			r.Use(h.RequireMember, requireFetchHeader)
			r.With(limit(20, time.Minute)).Post("/attachments", h.UploadAttachment)
			r.With(h.RequireAdmin, limit(20, time.Minute)).Post("/admin/logo", h.UploadLogo)
		})

		r.Group(func(r chi.Router) {
			r.Use(requireJSON)

			r.Get("/me", h.Me)
			r.With(limit(5, time.Minute)).Post("/auth/magic-link", h.RequestLink)
			r.Post("/auth/verify", h.VerifyLink)
			r.With(limit(10, time.Minute)).Post("/auth/verify-code", h.VerifyCode)
			r.Post("/auth/logout", h.Logout)
			r.Post("/unsubscribe", h.Unsubscribe)
			r.Get("/site/logo", h.SiteLogo)

			r.Group(func(r chi.Router) {
				r.Use(h.RequireReadAccess)
				r.Get("/posts", h.ListPosts)
				r.Get("/posts/similar", h.SimilarPosts)
				r.Get("/posts/{id}", h.GetPost)
				r.Get("/posts/{id}/comments", h.ListComments)
				r.Get("/roadmap", h.Roadmap)
				r.Get("/changelog", h.Changelog)
				r.Get("/categories", h.ListCategories)
				r.Get("/statuses", h.ListStatuses)
				r.Get("/attachments/{id}", h.GetAttachment)
				r.Head("/attachments/{id}", h.GetAttachment)
			})

			r.Group(func(r chi.Router) {
				r.Use(middleware.Timeout(60*time.Second), h.RequireMember)
				r.Post("/auth/logout-all", h.LogoutAll)
				r.Post("/auth/embed-token", h.CreateEmbedToken)
				r.Patch("/me", h.UpdateMe)
				r.Get("/me/activity", h.UserActivity)
				r.Get("/notifications", h.Notifications)
				r.Post("/notifications/read", h.MarkNotificationsRead)
				r.Post("/posts", h.CreatePost)
				r.Patch("/posts/{id}", h.UpdatePost)
				r.Delete("/posts/{id}", h.DeletePost)
				r.Post("/posts/{id}/vote", h.ToggleVote)
				r.Post("/posts/{id}/follow", h.ToggleFollow)
				r.Post("/posts/{id}/comments", h.CreateComment)
				r.Patch("/comments/{id}", h.EditComment)
				r.Delete("/comments/{id}", h.DeleteComment)
				r.Delete("/attachments/{id}", h.DeleteAttachment)
			})

			r.Group(func(r chi.Router) {
				r.Use(middleware.Timeout(60*time.Second), h.RequireAdmin)
				r.Put("/posts/{id}/status", h.SetStatus)
				r.Put("/posts/{id}/changelog", h.SetChangelog)
				r.Get("/posts/{id}/events", h.PostEvents)
				r.Post("/posts/{id}/merge", h.MergePost)
				r.Get("/admin/triage", h.Triage)
				r.Get("/admin/insights", h.Insights)
				r.Post("/admin/posts/bulk-status", h.BulkSetStatus)
				r.With(h.RequireSession).Get("/admin/settings", h.GetAdminSettings)
				r.With(h.RequireSession).Put("/admin/settings", h.UpdateAdminSettings)
				r.Post("/admin/webhook/test", h.TestWebhook)
				r.With(h.RequireSession).Get("/admin/deliveries", h.Deliveries)
				r.Delete("/admin/logo", h.RemoveLogo)
				r.Get("/admin/api-tokens", h.ListAPITokens)
				r.Post("/admin/api-tokens", h.CreateAPIToken)
				r.Delete("/admin/api-tokens/{id}", h.RevokeAPIToken)
				r.With(h.RequireSession).Post("/admin/deliveries/retry-mail", h.RetryMail)
				r.Post("/admin/digest/preview", h.SendDigestPreview)
				r.Post("/admin/categories", h.CreateCategory)
				r.Patch("/admin/categories/{id}", h.UpdateCategory)
				r.Delete("/admin/categories/{id}", h.DeleteCategory)
				r.Post("/admin/statuses", h.CreateStatus)
				r.Patch("/admin/statuses/{slug}", h.RenameStatus)
				r.Delete("/admin/statuses/{slug}", h.DeleteStatus)
				r.Post("/admin/import/preview", h.PreviewImport)
				r.Post("/admin/import", h.RunImport)
				r.With(h.RequireSession).Get("/admin/export", h.ExportCSV)
				r.With(h.RequireSession).Get("/admin/users", h.ListUsers)
				r.With(h.RequireSession).Patch("/admin/users/{id}/role", h.SetUserRole)
			})

			r.NotFound(func(w http.ResponseWriter, r *http.Request) {
				writeError(w, http.StatusNotFound, "not_found", "Not found.")
			})
		})
	})

	if o.Static != nil {
		r.With(middleware.Compress(5)).Handle("/*", SPAHandler(o.Static, func(r *http.Request) service.PageMeta {
			return o.Service.PageMetaFor(r.Context(), r.URL.Path)
		}))
	}
	if o.RateLimit {
		return r
	}
	mux := r
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if h.tryServeFastPublicGET(w, r) {
			return
		}
		mux.ServeHTTP(w, r)
	})
}

func (h *Handler) Health(w http.ResponseWriter, r *http.Request) {
	w.Header()["Cache-Control"] = hdrNoStore
	ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
	defer cancel()
	if err := h.db.PingContext(ctx); err != nil {
		writeError(w, http.StatusServiceUnavailable, "unhealthy", "Database unavailable.")
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}
