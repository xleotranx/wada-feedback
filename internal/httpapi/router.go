// Package httpapi is the HTTP layer: decode, validate input shape, call the service, encode.
package httpapi

import (
	"context"
	"database/sql"
	"io/fs"
	"log/slog"
	"net/http"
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
}

type Options struct {
	Service      *service.Service
	DB           *sql.DB // for the health check
	Log          *slog.Logger
	SecureCookie bool  // true when served over HTTPS
	Static       fs.FS // built SPA (web/dist); nil = API only
	RateLimit    bool  // disable in tests
	TrustProxy   bool  // trust X-Forwarded-For / X-Real-IP when behind a reverse proxy
}

// NewRouter is the readable map of the whole API.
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
	r.Use(middleware.RequestID)
	if o.TrustProxy {
		r.Use(middleware.RealIP)
	}
	r.Use(requestLogger(o.Log),
		middleware.Recoverer, middleware.CleanPath,
		middleware.Timeout(15*time.Second), securityHeaders)

	r.Get("/healthz", h.Health)

	r.Route("/api", func(r chi.Router) {
		r.Use(requireJSON, noStore)
		r.Use(limit(120, time.Minute))
		r.Use(h.LoadSession) // sets user in ctx if cookie valid

		r.Get("/me", h.Me)
		r.With(limit(5, time.Minute)).Post("/auth/magic-link", h.RequestLink)
		r.Get("/auth/verify", h.VerifyLink)  // ?token=…  → sets cookie, redirects
		r.Get("/unsubscribe", h.Unsubscribe) // ?u=&token=… → opt out, redirects
		r.Post("/auth/logout", h.Logout)

		r.Get("/posts", h.ListPosts) // ?sort=top|new&status=&q=&cursor=
		r.Get("/posts/similar", h.SimilarPosts)
		r.Get("/posts/{id}", h.GetPost)
		r.Get("/posts/{id}/comments", h.ListComments)
		r.Get("/roadmap", h.Roadmap)

		r.Group(func(r chi.Router) {
			r.Use(h.RequireMember)
			r.Patch("/me", h.UpdateMe) // display name & email preference
			r.Get("/me/activity", h.UserActivity)
			r.Post("/posts", h.CreatePost)
			r.Patch("/posts/{id}", h.UpdatePost) // own + open only
			r.Delete("/posts/{id}", h.DeletePost)
			r.Post("/posts/{id}/vote", h.ToggleVote)
			r.Post("/posts/{id}/comments", h.CreateComment)
			r.Delete("/comments/{id}", h.DeleteComment)
		})

		r.Group(func(r chi.Router) {
			r.Use(h.RequireAdmin)
			r.Put("/posts/{id}/status", h.SetStatus) // {status, response}
		})

		r.NotFound(func(w http.ResponseWriter, r *http.Request) {
			writeError(w, http.StatusNotFound, "not_found", "Not found.")
		})
	})

	if o.Static != nil {
		r.With(middleware.Compress(5)).Handle("/*", SPAHandler(o.Static))
	}
	return r
}

func (h *Handler) Health(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
	defer cancel()
	if err := h.db.PingContext(ctx); err != nil {
		writeError(w, http.StatusServiceUnavailable, "unhealthy", "Database unavailable.")
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}
