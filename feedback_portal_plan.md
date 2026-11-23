# Feedback Portal: Research & Plan

> Working name: **wada-feedback** (placeholder, rename freely)
> Stack: **Go + chi** (API) · **React + TanStack Router + TanStack Query** (SPA) · **SQLite** · single binary

---

## 1. Vision

A place where **non-technical users** can share an idea or feedback with a company, see what others asked for, add their vote, and follow what happens to it. No GitHub account, no passwords, no learning curve.

**Minimalist from design to architecture** means:

| Layer | Minimalist means… |
|---|---|
| Product | Few features, each one done well. Every screen answers one question. |
| Design | One font, one accent color, lots of white space, no icon soup. |
| Frontend | Few dependencies, plain CSS, server state stays in TanStack Query (no Redux/Zustand). |
| Backend | Standard library first; chi only for routing and middleware. No ORM, no DI framework. |
| Data | One SQLite file. No Redis, no queue, no search engine. |
| Ops | One binary (SPA embedded with `go:embed`), one container, one volume. |

### Guiding rules
1. **If it isn't needed for the core loop (post → vote → follow status), leave it out.**
2. **Boring tech.** Use the standard library when it's good enough.
3. **Each dependency must earn its place** (see the dependency budget in §9).
4. **Delete before you add.**

---

## 2. Research summary

### 2.1 What Fider does (reference only, not a spec)
- Users submit ideas (Markdown), comment, and vote (1 vote per user per post).
- Statuses: Open → Planned → Started → Completed / Declined / Duplicate. Voting locks once a post is closed.
- Tags (public/private), public roadmap, email + OAuth login, branding, REST API, webhooks.

### 2.2 What we keep, change, or skip

| Fider feature | Our decision | Why |
|---|---|---|
| Submit idea + vote | ✅ **Keep** (the core) | This is the product |
| Comments | ✅ Keep (plain text) | Lets people add context and helps the team clarify |
| Statuses | ✅ Keep, reduced to 5 | Closes the feedback loop |
| Duplicate merging | ⏸ Later | Instead: show **similar posts while typing** to prevent duplicates |
| Tags | ⏸ Later (or 1 fixed "category") | Admin overhead; not needed at small scale |
| Roadmap page | ✅ Keep, as a *filtered view* | Costs nothing: it's just the list grouped by status |
| OAuth (Google/GitHub) | ❌ Skip in MVP | **Magic-link email** is simpler for non-tech users |
| Markdown | ❌ Plain text + auto-links | Less to learn, less XSS risk, no parser dependency |
| Multi-tenant / branding | ❌ Single company per deploy | Huge complexity saver |
| Webhooks / API keys | ⏸ Later | |
| Notifications | ✅ Minimal: one email when *your* post's status changes | This is what makes users feel heard |

### 2.3 Tech research notes
- **chi v5** (latest `v5.5.0`, 2026-10-14; see §9 for all verified versions): lightweight, `net/http`-compatible router. Comes with useful middleware (`RequestID`, `RealIP`, `Logger`, `Recoverer`, `Timeout`, `Compress`, `CleanPath`). The sibling package `go-chi/httprate` gives rate limiting.
- **TanStack Router v1**: type-safe, file-based routing via Vite plugin, typed search params (great for `?sort=top&status=planned`), and route loaders that work with Query.
- **TanStack Query v5**: `queryOptions()` lets a route loader (`ensureQueryData`) and a component (`useSuspenseQuery`) share one query definition, which gives instant navigation with no loading flash. Optimistic updates for voting.
- **TanStack Start** (full-stack SSR) was considered and **rejected**: the Go backend owns the server, so a plain Vite SPA is simpler.
- **SQLite via `modernc.org/sqlite`**: pure Go, no CGO, cross-compiles easily, and **FTS5** is available for "similar posts" search.

---

## 3. Scope

### 3.1 Roles
| Role | Can do |
|---|---|
| **Visitor** (not signed in) | Browse, search, read posts and comments, view the roadmap |
| **Member** (email verified) | Everything above + submit posts, vote, comment, edit/delete own post (while status = `open`) |
| **Admin** | Everything above + change status, write an official response, delete any post/comment, manage admins |

The first user to sign in with `ADMIN_EMAIL` (from env) becomes admin.

### 3.2 MVP features
1. **Board**: list of posts, sort (`Top` / `New`), filter by status, search.
2. **Submit idea**: title + description; similar posts shown live while typing the title.
3. **Vote**: one toggle per member per post; optimistic UI.
4. **Post detail**: description, vote count, status badge, official admin response, comments.
5. **Comments**: plain text, flat (no threads).
6. **Roadmap**: three columns, `Planned · In progress · Done`.
7. **Sign in**: enter email → receive link → done. No password, no username (display name is optional and asked once).
8. **Admin**: change status + write response inline on the post page (no separate admin panel in MVP).
9. **Email notification**: post author (and voters, optionally) get emailed on status change.

### 3.3 Non-goals (MVP)
OAuth/SSO, multi-tenancy, tags, attachments/images, threaded comments, reactions, Markdown, i18n, analytics dashboards, webhooks, real-time updates (WebSockets/SSE).

### 3.4 Statuses
```
open ──▶ planned ──▶ in_progress ──▶ done
  │                                  
  └────────────▶ declined
```
- `done` and `declined` are **closed**: voting and commenting are locked.
- Admin can move between any statuses (and reopen).

---

## 4. UX & Design

### 4.1 Design principles
- **Content first**: the post title is the hero; chrome is barely visible.
- **One primary action per screen** (e.g. "Share an idea").
- **Readable width**: content column max `680px`, centered.
- **No modals** except confirm-delete. Prefer full pages, which are linkable and simpler.
- **Accessible by default**: semantic HTML, visible focus ring, 4.5:1 contrast, works with keyboard only.

### 4.2 Design tokens (the whole design system)
Implemented in `web/src/styles/global.css`; components reference tokens only.

| Group | Scale |
|---|---|
| Neutral | `--gray-50 … --gray-900` (cool tint; `--text` is `gray-900`, not black) |
| Surfaces | `--bg`, `--surface`, `--surface-2`, and three border tiers: `--border` (dividers), `--border-strong` (empty states), `--border-control` (inputs/buttons, ≥3:1) |
| Brand | `--accent` (#2563eb / #74a0ff) with `--accent-contrast` so button labels pass AA in **both** themes |
| Status | `--s-open/planned/progress/done/declined`, each ≥4.5:1 on `--bg` and `--surface` |
| Type | 12 / 14 / 16 / 20 / 30 px, line-height 1.2 (display) / 1.6 (body) |
| Space | 4 / 8 / 12 / 16 / 20 / 24 / 32 / 40 / 48 / 64 |
| Radius | 6 / 8 / 12 |
| Shadow | `--shadow-xs` (raised) → `--shadow-lg` (floating), transparent black, used only for the toast |

Dark mode overrides semantics, not the scale: surfaces rise with lightness, muted text
lightens, and the lighter accent takes a **dark** label (`--accent-contrast: #0b1220`) —
white on a light blue would have been 3.2:1.

### 4.3 Components (complete list, around 10)
`Button` · `Input` · `Textarea` · `VoteButton` · `StatusBadge` · `PostRow` · `CommentItem` · `EmptyState` · `Header` · `Toast`

### 4.4 Wireframes

**Board `/`**
```
┌──────────────────────────────────────────────────────┐
│  ACME Feedback                 Roadmap    Sign in    │
├──────────────────────────────────────────────────────┤
│                                                      │
│   What should we build next?                         │
│   [ Share an idea                              ]  ←  primary CTA
│                                                      │
│   Top · New        All ▾          🔍 Search…          │
│   ─────────────────────────────────────────────      │
│   ┌────┐                                             │
│   │ ▲  │  Dark mode for the mobile app               │
│   │ 42 │  PLANNED · 8 comments                       │
│   └────┘                                             │
│   ┌────┐                                             │
│   │ ▲  │  Export invoices to CSV                     │
│   │ 17 │  OPEN · 2 comments                          │
│   └────┘                                             │
│                    Load more                         │
└──────────────────────────────────────────────────────┘
```

**New idea `/new`**
```
   Share an idea
   Title
   [ Export reports to Excel_______________ ]
     Similar ideas already posted:
       ▲ 17  Export invoices to CSV        → vote instead?
   Tell us more (optional)
   [                                          ]
   [                                          ]
                                   [ Post idea ]
```

**Post `/p/42-dark-mode`**
```
   ← All ideas
   ┌────┐  Dark mode for the mobile app
   │ ▲  │  PLANNED · by Lan · 3 days ago
   │ 42 │
   └────┘  Description text…

   ┃ Official response — ACME team
   ┃ We're starting on this in Q1!

   [Admin: Status ▾  Response …  Save]      (admins only)

   8 comments
   ─ Minh · 2d   Would love this for night shifts.
   [ Write a comment…                ] [Send]
```

**Sign in `/signin`**: one email field → "Check your inbox" screen.

### 4.5 Microcopy tone
Friendly and plain: "Share an idea" (not "Create post"), "Thanks! We read every idea." Never mention technical terms such as "issue", "repo", or "ticket".

---

## 5. Architecture

### 5.1 Overview
```mermaid
flowchart LR
  U["Browser (React SPA)"] -->|"HTTPS JSON /api/*"| S
  U -->|"GET /* static"| S
  subgraph S["Single Go binary"]
    R["chi router + middleware"] --> H["handlers (HTTP layer)"]
    H --> SV["service (business rules)"]
    SV --> ST["store (SQL via sqlc)"]
    SV --> M["mailer (SMTP)"]
    R --> FS["embedded SPA (go:embed dist/)"]
  end
  ST --> DB[("SQLite file + FTS5")]
  M --> SMTP["SMTP provider"]
```

- **One process, one port.** `/api/*` goes to JSON handlers; everything else serves the embedded SPA (falling back to `index.html` for client routes).
- **Three thin layers**: `http` (decode, validate, encode) → `service` (rules: "can't vote on closed post") → `store` (SQL). No interfaces until a second implementation actually exists (exception: `Mailer`, so it can be faked in tests and dev).
- **Email sending** runs in a goroutine with a small buffered channel (no queue infra). Failures are logged. Acceptable at this scale.

### 5.2 Request lifecycle
```mermaid
sequenceDiagram
  participant B as Browser
  participant C as chi middleware
  participant H as Handler
  participant S as Service
  participant D as SQLite
  B->>C: POST /api/posts/42/vote (cookie)
  C->>C: RequestID, RealIP, Logger, Recoverer, RateLimit
  C->>C: LoadSession → ctx user
  C->>H: RequireMember OK
  H->>S: ToggleVote(user, 42)
  S->>D: tx: check status, insert/delete vote, update count
  D-->>S: ok
  S-->>H: {voted:true, votes:43}
  H-->>B: 200 JSON
```

---

## 6. Backend (Go + chi)

### 6.1 Project layout
```
feedback/
├── cmd/server/main.go          # wire config, db, mailer, router; graceful shutdown
├── internal/
│   ├── config/config.go        # env vars → struct (stdlib only)
│   ├── http/
│   │   ├── router.go           # all chi routes in ONE file (readable map of the API)
│   │   ├── middleware.go       # session, requireMember, requireAdmin
│   │   ├── respond.go          # JSON(), Error() helpers
│   │   ├── posts.go  votes.go  comments.go  auth.go  admin.go
│   ├── service/                # business rules, one file per domain
│   │   ├── posts.go  votes.go  comments.go  auth.go
│   ├── store/
│   │   ├── migrations/*.sql    # embedded
│   │   ├── queries/*.sql       # sqlc input
│   │   └── db/                 # sqlc generated code
│   └── mail/mail.go            # Mailer interface: SMTP + Console (dev)
├── web/                        # React app (see §7)
│   └── embed.go                # //go:embed dist
├── Makefile
├── Dockerfile
└── sqlc.yaml
```

### 6.2 Router sketch
```go
r := chi.NewRouter()
r.Use(middleware.RequestID, middleware.RealIP, middleware.Logger,
      middleware.Recoverer, middleware.CleanPath,
      middleware.Timeout(15*time.Second))

r.Route("/api", func(r chi.Router) {
    r.Use(middleware.AllowContentType("application/json"))
    r.Use(httprate.LimitByIP(120, time.Minute))
    r.Use(h.LoadSession)                       // sets user in ctx if cookie valid

    r.Get("/me", h.Me)
    r.Post("/auth/magic-link", httprate.LimitByIP(5, time.Minute)(h.RequestLink))  // strict limit
    r.Get("/auth/verify", h.VerifyLink)        // ?token=…  → sets cookie, redirects
    r.Post("/auth/logout", h.Logout)

    r.Get("/posts", h.ListPosts)               // ?sort=top|new&status=&q=&cursor=
    r.Get("/posts/similar", h.SimilarPosts)    // ?q=title
    r.Get("/posts/{id}", h.GetPost)
    r.Get("/posts/{id}/comments", h.ListComments)
    r.Get("/roadmap", h.Roadmap)

    r.Group(func(r chi.Router) {
        r.Use(h.RequireMember)
        r.Patch("/me", h.UpdateMe)             // display name
        r.Post("/posts", h.CreatePost)
        r.Patch("/posts/{id}", h.UpdatePost)   // own + open only
        r.Delete("/posts/{id}", h.DeletePost)
        r.Post("/posts/{id}/vote", h.ToggleVote)
        r.Post("/posts/{id}/comments", h.CreateComment)
        r.Delete("/comments/{id}", h.DeleteComment)
    })

    r.Group(func(r chi.Router) {
        r.Use(h.RequireAdmin)
        r.Put("/posts/{id}/status", h.SetStatus)   // {status, response}
    })
})

r.Handle("/*", web.SPAHandler())  // static files + index.html fallback
```

### 6.3 Conventions
- **Errors**: one JSON shape everywhere: `{"error": {"code": "post_closed", "message": "Voting is closed for this idea."}}`. The service returns typed errors and the handler maps them to HTTP codes in a single function.
- **Validation**: hand-written in the service (title 5–120 chars, description ≤ 5,000, comment 1–2,000). No validation library.
- **Logging**: `log/slog` JSON in prod, text in dev.
- **Config** (env): `ADDR`, `DATABASE_PATH`, `BASE_URL`, `SESSION_SECRET`, `ADMIN_EMAIL`, `SMTP_URL`, `SITE_NAME`, `ENV=dev|prod`.
- **IDs**: SQLite `INTEGER PRIMARY KEY`; post URLs use `/{id}-{slug}` (the slug is cosmetic and ignored by the lookup).
- **Pagination**: cursor-based (`?cursor=`) for `new`; offset-based is fine for `top` at this scale.
- **Graceful shutdown**: `http.Server.Shutdown` on SIGTERM.

---

## 7. Frontend (React + TanStack)

### 7.1 Tooling
Vite 8 · React 19.3 · TypeScript 7 (strict) · TanStack Router (file-based) · TanStack Query v5 · **plain CSS with the tokens from §4.2** (one `global.css` plus CSS Modules per component). No UI kit, no CSS-in-JS.

> [!NOTE]
> Tailwind is a valid alternative if the team prefers it. Plain CSS is chosen because there are about 10 components and the tokens already form the "design system". Zero extra build config.

### 7.2 Structure
```
web/
├── index.html
├── vite.config.ts           # router plugin, dev proxy /api → :8080
└── src/
    ├── main.tsx             # QueryClient + RouterProvider
    ├── api/
    │   ├── client.ts        # fetch wrapper: JSON, credentials, ApiError
    │   ├── types.ts         # Post, Comment, User, Status (mirrors Go structs)
    │   └── queries.ts       # queryOptions() + mutation hooks per resource
    ├── routes/
    │   ├── __root.tsx       # <Header/> + <Outlet/>; loads /me
    │   ├── index.tsx        # board; validateSearch {sort, status, q}
    │   ├── new.tsx          # beforeLoad: require member → redirect /signin
    │   ├── p.$postId.tsx    # post detail + comments
    │   ├── roadmap.tsx
    │   ├── signin.tsx
    │   └── signin.check.tsx # "check your inbox"
    ├── components/          # the ~10 components from §4.3
    └── styles/global.css
```

### 7.3 Data patterns
```ts
// api/queries.ts
export const postsQuery = (s: BoardSearch) => queryOptions({
  queryKey: ['posts', s],
  queryFn: () => api.get<PostPage>('/posts', s),
})

// routes/index.tsx
export const Route = createFileRoute('/')({
  validateSearch: (s): BoardSearch => ({
    sort: s.sort === 'new' ? 'new' : 'top',
    status: isStatus(s.status) ? s.status : undefined,
    q: typeof s.q === 'string' ? s.q : undefined,
  }),
  loaderDeps: ({ search }) => search,
  loader: ({ context, deps }) => context.queryClient.ensureQueryData(postsQuery(deps)),
  component: Board,
})
```
- **Filters live in the URL** (typed search params), so the board is shareable and the back button works. No client state store.
- **Auth state** = `useQuery(meQuery)`. Protected routes use `beforeLoad` to redirect to `/signin?redirect=…`.
- **Voting** = `useMutation` with an optimistic update (`onMutate` sets `voted`/`votes`, `onError` rolls back, `onSettled` invalidates).
- **Similar posts**: debounce the title input (300 ms) → `useQuery(['similar', q], { enabled: q.length > 3 })`.
- **Preload on hover**: `defaultPreload: 'intent'`, so post pages open instantly.

---

## 8. Data model

```mermaid
erDiagram
  users ||--o{ posts : writes
  users ||--o{ votes : casts
  users ||--o{ comments : writes
  users ||--o{ sessions : has
  posts ||--o{ votes : receives
  posts ||--o{ comments : has

  users {
    int id PK
    text email UK
    text name
    text role "member|admin"
    datetime created_at
  }
  posts {
    int id PK
    int author_id FK
    text title
    text body
    text status "open|planned|in_progress|done|declined"
    text response "admin official reply"
    int response_by FK
    int vote_count "denormalized"
    int comment_count "denormalized"
    datetime created_at
    datetime updated_at
  }
  votes {
    int post_id PK
    int user_id PK
    datetime created_at
  }
  comments {
    int id PK
    int post_id FK
    int author_id FK
    text body
    datetime created_at
  }
  sessions {
    text token_hash PK
    int user_id FK
    datetime expires_at
  }
  login_tokens {
    text token_hash PK
    text email
    datetime expires_at
    datetime used_at
  }
```

Notes:
- `vote_count` / `comment_count` are updated in the same transaction, which keeps "Top" sorting a cheap indexed query.
- Indexes: `posts(status, vote_count DESC)`, `posts(created_at DESC)`, `comments(post_id, created_at)`.
- `posts_fts` is an FTS5 virtual table on `(title, body)`, kept in sync with triggers. It powers both search and "similar posts".
- SQLite pragmas: `journal_mode=WAL`, `foreign_keys=ON`, `busy_timeout=5000`, `synchronous=NORMAL`.
- Only hashes of tokens are stored (SHA-256), never raw tokens.

---

## 9. Dependency budget (latest versions, checked 2026-11-24)

> [!NOTE]
> Checked against the live registries (`npm view`, `proxy.golang.org`, `go.dev/dl`) on 2026-11-24. The rule is **always the latest stable**: pin exact versions in `go.mod` / `package-lock.json` and upgrade with Renovate or Dependabot.

### Toolchain
| Tool | Version | Notes |
|---|---|---|
| **Go** | **1.27.4** | `go 1.27` in `go.mod`; use the `toolchain` directive |
| **Node.js** | **26.7.0** | Node 26 is the active LTS line; set `"engines": {"node": ">=26"}` |
| **sqlc** *(dev tool)* | **v1.31.1** | `go tool sqlc` via a `tool` directive in `go.mod` (no global install needed) |

### Go modules
| Module | Version | Purpose |
|---|---|---|
| `github.com/go-chi/chi/v5` | **v5.5.0** (2026-10-14) | Routing + middleware |
| `github.com/go-chi/httprate` | **v0.16.1** (2026-10-08) | Rate limiting |
| `modernc.org/sqlite` | **v1.63.0** (2026-11-22) | Pure-Go SQLite driver (FTS5), no CGO |
| `github.com/pressly/goose/v3` | **v3.30.1** (2026-11-12) | Embedded SQL migrations |

Everything else comes from the standard library: `net/http`, `log/slog`, `encoding/json`, `crypto/rand`, `net/smtp`, `embed`.

### Frontend (npm)
| Package | Version | Type |
|---|---|---|
| `react` / `react-dom` | **19.3.1** | runtime |
| `@tanstack/react-router` | **1.170.46** | runtime |
| `@tanstack/react-query` | **5.108.4** | runtime |
| `vite` | **8.3.8** | dev (Rolldown-based bundler) |
| `@vitejs/plugin-react` | **6.3.0** | dev |
| `@tanstack/router-plugin` | **1.169.0** | dev (file-based route generation) |
| `@tanstack/react-router-devtools` | **1.167.4** | dev |
| `@tanstack/react-query-devtools` | **5.108.4** | dev |
| `typescript` | **7.0.2** | dev (native Go-based `tsc`, much faster type checks) |
| `vitest` | **5.1.1** | dev |
| `@testing-library/react` | **16.3.3** | dev |

**4 runtime npm deps.** Adding a fifth requires a written reason.

### Notes on the latest versions
- **Router plugin import**: use the current export, `import { tanstackRouter } from '@tanstack/router-plugin/vite'`, placed **before** `react()` in `vite.config.ts`. The older `TanStackRouterVite` name is deprecated.
- **Devtools package** is `@tanstack/react-router-devtools`. The old `@tanstack/router-devtools` is deprecated.
- **TypeScript 7** is used only for `tsc --noEmit` type checking. Vite/Rolldown handles transpiling, so the native compiler doesn't affect the build.
- **Go 1.27 `tool` directive**: run `go get -tool github.com/sqlc-dev/sqlc/cmd/sqlc@v1.31.1`, then `go tool sqlc generate`. This keeps dev tools versioned in `go.mod`.
- **Compatibility to verify at scaffold (M0)**: that Vitest 5 and plugin-react 6 work with Vite 8, and that TanStack Router 1.170 works with React 19.3. The scaffold will run `npm ls` and a smoke build to confirm.

---

## 10. Auth & security

**Magic link flow**
1. `POST /api/auth/magic-link {email}` → create 32-byte random token, store its hash with a 15-minute expiry, email the link `BASE_URL/api/auth/verify?token=…`. The response is **always 200** so it never reveals whether an email exists.
2. `GET /api/auth/verify` → check the hash, unused, and not expired → mark it used → upsert user → create a session → set the cookie → redirect to `/` (or `redirect` param). New users are asked for an optional display name.
3. In dev, `ConsoleMailer` prints the link to the terminal.

**Session cookie**: `HttpOnly; Secure; SameSite=Lax; Path=/`, 30-day sliding expiry, random token with the hash stored in `sessions`.

**CSRF**: `SameSite=Lax` plus all mutations requiring `Content-Type: application/json` (`AllowContentType`) means cross-site forms can't forge requests. Same-origin deployment, so **no CORS** in prod (the Vite dev proxy avoids CORS in dev too).

**Other measures**
- Rate limits: global 120/min/IP; magic-link 5/min/IP and 3 per 15 minutes per email; posts 10/hour/user.
- Output is plain text rendered by React (auto-escaped). Linkify with `rel="noopener nofollow ugc"`.
- Security headers middleware: `Content-Security-Policy: default-src 'self'`, `X-Content-Type-Options`, `Referrer-Policy`, `Frame-Options`.
- Request body limit: `http.MaxBytesReader` at 64 KB.

---

## 11. Testing strategy
| Level | What | Tools |
|---|---|---|
| Service | Business rules (closed post can't be voted, only author edits, etc.) | `go test`, real SQLite `:memory:` |
| HTTP | Each route: status codes, auth guards, JSON shape | `httptest` + chi router |
| Frontend unit | VoteButton optimistic logic, search param validation | Vitest + Testing Library |
| E2E (later) | Sign in → post → vote → admin changes status | Playwright (optional, M4) |

Use real SQLite in tests instead of mocks. It's fast and catches SQL bugs.

---

## 12. Dev workflow & deployment

**Dev**
```bash
make dev        # runs: air (or `go run`) on :8080  +  vite on :5173 (proxy /api → :8080)
make gen        # sqlc generate + tanstack route gen
make test       # go test ./... && npm test
```

**Build**: `npm run build` → `web/dist` → `go build` embeds it → **one ~20 MB binary**.

**Docker** (multi-stage): `node:26-alpine` builds the SPA → `golang:1.27-alpine` builds a static binary (`CGO_ENABLED=0`) → `gcr.io/distroless/static` final image. Mount a volume at `/data` for `feedback.db`.

**Hosting**: any VPS, Fly.io, or Railway; one container plus one volume. Backups: `sqlite3 .backup` cron, or Litestream (optional) to S3.

---

## 13. Milestones

| # | Milestone | Deliverable | Est. |
|---|---|---|---|
| **M0** | Skeleton | Repo, Makefile, chi server + embedded Vite SPA, health check, migrations, CI | 1 day |
| **M1** | Read path | Seeded posts; Board (sort/filter/search) + Post detail pages; design tokens + core components | 2–3 days |
| **M2** | Auth | Magic link, sessions, `/me`, protected routes, console mailer | 2 days |
| **M3** | Write path | Create/edit/delete post, similar posts, vote (optimistic), comments | 3 days |
| **M4** | Admin + loop | Status change + official response, roadmap page, status-change emails | 2 days |
| **M5** | Polish & ship | Empty/error states, dark mode, a11y pass, rate limits, security headers, Dockerfile, deploy | 2 days |

**MVP is about 2–2.5 weeks for one developer.**

### Post-MVP candidates (only if users ask)
Tags/categories · merge duplicates · Google sign-in · weekly digest email for admins · CSV export · webhooks (Slack) · custom logo/accent color via settings · i18n (e.g. Vietnamese/English).

---

## 14. Open questions

> [!IMPORTANT]
> Please confirm or adjust these before scaffolding starts:

1. **Database**: SQLite (recommended for minimalism) or PostgreSQL (if you expect multiple app instances or already run Postgres)?
2. **Sign-in**: is magic-link email OK, or do you want **anonymous posting** (name + email, no verification) to lower friction even more?
3. **Tenancy**: one company per deployment (recommended), or one install hosting many companies?
4. **Privacy**: should the board be public, or only visible to signed-in users / a company email domain?
5. **Styling**: plain CSS + tokens (recommended) or Tailwind?
6. **Language**: English only, or Vietnamese + English from day one?
