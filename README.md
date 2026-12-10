# wada-feedback

A small, self-hosted feedback board. People share an idea, vote on it, discuss it,
and follow it from **open** to **shipped** — without creating an account or remembering
a password.

The whole app is one Go binary with the React SPA embedded, backed by a single SQLite
file. No Redis, no queue, no external services.

## Features

- **Board** — full-text search, **My ideas & votes**, and one **Filters** control for status, topic, and sorting by Most votes, Newest, or Trending (most votes in the last 14 days).
- **Share an idea (draft-first)** — start with a title, add optional details or a topic, and see similar ideas as you type. Text drafts are saved in the browser. Visitors verify by email and then come back to review and post. Signed-in members can attach up to 3 photos or screenshots (click, drop, or paste).
- **Image attachments** — PNG, JPEG, and GIF uploads resized (≤1600 px) and re-encoded in pure Go (stripping EXIF metadata), stored alongside SQLite.
- **Vote & Discuss** — one vote per member per idea with optimistic UI updates (a vote clicked while signed out is cast after sign-in), plus flat comments with optional image attachments; authors can edit a comment for 15 minutes after posting. Post bodies, comments, and official responses support a safe Markdown subset (bold, italic, links, lists, quotes, code, fenced code blocks).
- **Follow & in-app inbox** — follow an idea without voting; replies, official responses, and status changes land in a notification inbox with an unread badge in the header.
- **Roadmap** — ideas grouped into Planned / In progress / Done (newest shipped first); admins move a card between columns in place, and each column links to the full list on the board.
- **Changelog** — admins publish shipped ideas to a public **What's new** page; each entry shows the official response, images, and a link back to the idea. Publishing emails the author and voters and emits a `changelog.published` webhook. The embed widget has a matching tab.
- **Passwordless sign-in** — email a one-time magic link, plus a 6-digit code for when the link opens in another app; no passwords, no OAuth setup. The link and code only work in the browser that requested them (codes allow 5 wrong tries each and 20 per email per day, after which only the link works), and the token travels in the URL fragment so it never reaches server logs. Supports multiple admins (`ADMIN_EMAIL` comma-separated or promoted in `/admin/settings`), optional email-domain allowlists, and "sign out everywhere".
- **Two-way notifications & webhooks** — email alerts for admins on new posts, authors/commenters on replies, and voters on official responses and status changes (unsubscribe opens a confirmation page). Emails are queued durably in SQLite and retried after SMTP failures or restarts. Plus HMAC-signed JSON webhooks (`post.created`, `comment.created`, `post.status_changed`, `changelog.published`) for Slack, Discord, Teams, or n8n. The signature covers a timestamp header (`X-Webhook-Timestamp` + `.` + body) and private-network targets are blocked unless `WEBHOOK_ALLOW_PRIVATE=true`.
- **Triage queue (`/admin`)** — new ideas, ideas with comments and no official response, stale planned work, and shipped ideas waiting for a release note in one queue; one save sets the status/response (and emails the author and voters when either changes), and can publish the changelog. Publishing requires an official response, which becomes the release note. The app sends members a receipt if they have status emails turned on.
- **Workspace settings (`/admin/settings`)** — customize site name, board hero copy, accent colour and logo (each card saves on its own), manage topics/categories and statuses, configure webhooks & private-board/domain rules, turn on a weekly admin summary email, see outgoing email and webhook deliveries (with "Retry now" for queued mail), create API tokens, export ideas and comments as CSV, promote admins, and copy the embed widget snippet.
- **Insights (`/admin/insights`)** — new ideas, votes, comments and members over the last 30 days against the 30 before, weekly charts for the last 12 weeks, the most wanted open ideas, the ideas waiting longest for a reply, and the median time to first response and to ship.
- **API tokens** — admins create named read-only or read-and-write tokens for scripts and integrations (`Authorization: Bearer wfk_…`). A token acts as the admin who created it, is stored only as a hash, shows when it was last used, and can be revoked. Tokens cannot reach sign-in routes, manage other tokens, or read admin PII (users, settings, exports, and delivery logs are session-only).
- **Sharing & SEO** — idea, roadmap and changelog pages get their own title, description and Open Graph tags for link previews; `/robots.txt` and `/sitemap.xml` are served (private workspaces are `noindex` and expose no sitemap).
- **Embeddable widget** — drop `<script src="…/widget.js" defer></script>` on any site to open `/embed` in a modal (guarded by configured `embedOrigins` CSP `frame-ancestors`). Cross-site host pages sign in through a popup, because the iframe cannot receive the session cookie.
- **Triage tools** — merge duplicate posts (transferring unique votes and linking the duplicate) and post on behalf of a customer so they receive status updates.
- **Decision history** — every idea keeps an append-only timeline of status, response, merge, and changelog events while it exists; admins see it in the idea controls, including for merged duplicates. Imports record only an accurate creation event, never invented status history.
- **CSV import** — bring ideas, vote counts, official responses, and comments from a CSV export. Preview first; statuses map automatically and missing topics are created.
- **Hosted free plan** — one isolated instance per team with 3 admin seats, an upgrade link, and a one-command provisioner (`deploy/provision.sh`).
- **Light and dark** — follows your system theme; the header toggle overrides it and is remembered.
- **English and Vietnamese** — UI and notification emails in both languages.
- **Guardrails** — closed/merged ideas stop accepting votes (comments are admin-only), plus rate limits, security headers, and request-body caps.

Statuses are named stages. Each has a fixed behavior — `open`, `planned`, `in_progress`, `done`,
or `declined` — and an editable name. Admins can rename a status or add another one to a
stage; deleting a status asks where its ideas should move (same stage only). `done` and
`declined` are closed; admins can reopen and move freely between statuses.

## Stack

| Layer | Choices |
|---|---|
| API | Go 1.27, chi v5, `net/http`, `log/slog` |
| Data | SQLite via `modernc.org/sqlite` (pure Go, no CGO), FTS5, embedded migrations, sqlc |
| Web | React 19, wouter, TanStack Query, TypeScript, plain CSS + CSS Modules, Vite |
| Mail | `net/smtp` in production, console mailer in development |
| Ship | SPA embedded with `go:embed`, distroless Docker image, one volume |

## Getting started

**Prerequisites:** Go 1.27.4+ and Node.js 26+ (npm).

```bash
git clone git@github.com:xleotranx/wada-feedback.git
cd wada-feedback
(cd web && npm ci)

make seed   # optional: demo users/posts; skips if the database already has posts
make dev
```

Then open **http://localhost:5173**. The API listens on **:8080**, and Vite proxies
`/api` to it. Health check: `http://localhost:8080/healthz`.

`make dev` runs both processes; press `Ctrl-C` once to stop both.

### Signing in (development)

1. Open `/signin` and submit any email address.
2. With no `SMTP_URL` configured, the sign-in email is printed in the terminal running
   `make dev`.
3. Open the printed link — you are signed in.

The demo seed creates `demo1@example.com` … `demo6@example.com`, so you can sign in as one
of them to see existing posts and votes. New accounts (and accounts without a display
name) are asked once for an optional display name.

To sign in as an admin, start the server with `ADMIN_EMAIL` set to your address; any
sign-in with that email gets the admin role. An `ADMIN_EMAIL` admin cannot be demoted in
the UI — remove the address from the environment and restart first.

```bash
ADMIN_EMAIL=you@example.com make dev
```

### Reset local data

`feedback.db` is gitignored. To start from scratch:

```bash
rm feedback.db
make seed
```

## Switching from another tool

Admins can import from **Settings → Import**. Download the CSVs on that card, fill
or export them, preview the result, then import.

- **Ideas CSV** — title is required. Optional: body, status, category, votes,
  author_email, author_name, response, created_at.
- **Comments CSV** — post_title and body are required. Optional: author_email,
  author_name, created_at.

Common export column names (description, details, upvotes, created, topic,
state, ...) are recognized. Statuses match by name, slug, stage, or common
labels such as "Under review" and "Shipped"; unknown values become the first
Open status. Missing topics are created. Vote counts are preserved, but
individual voter identities are not imported. Imported rows do not send emails
or webhooks. Re-running an import creates duplicates, so preview first.

## Configuration

Everything is configured through environment variables; there is no config file.

| Variable | Default | Notes |
|---|---|---|
| `ADDR` | `:8080` | HTTP listen address |
| `DATABASE_PATH` | `feedback.db` | SQLite file; created and migrated automatically |
| `UPLOADS_DIR` | `<db-dir>/uploads` | Local directory for uploaded images |
| `BASE_URL` | `http://localhost:5173` | Public origin. Used in magic links and notification links — **must be `https://`** when `ENV=prod` |
| `SESSION_SECRET` | _(empty)_ | HMAC key for token hashes. **Required** (≥ 32 chars) when `ENV=prod` |
| `ADMIN_EMAIL` | _(empty)_ | Comma-separated email address(es) granted the admin role on sign-in |
| `SMTP_URL` | _(empty)_ | `smtp://user:pass@host:587?from=Feedback%20<hello@example.com>`; `smtp://` requires STARTTLS and `smtps://` (port 465) uses implicit TLS. Add `?tls=off` only for a trusted local relay. Empty = console mailer. **Required** when `ENV=prod` |
| `STORAGE_QUOTA_MB` | `1000` | Attachment storage cap in MB; uploads stop at 90% so the admin can clean up. `0` = unlimited |
| `WEBHOOK_URL` | _(empty)_ | Default outbound webhook URL (can also be edited in `/admin/settings`) |
| `WEBHOOK_SECRET` | _(empty)_ | Optional HMAC-SHA256 secret sent in `X-Webhook-Signature` |
| `WEBHOOK_ALLOW_PRIVATE` | `false` | Allow webhook targets on loopback/RFC1918 hosts. Needed for self-hosted n8n/Mattermost; blocked by default to prevent SSRF |
| `SITE_NAME` | `Feedback` | Product name shown in the UI and emails |
| `PLAN` | `standard` | `free` includes 3 admin seats; `standard` is unlimited |
| `UPGRADE_URL` | _(empty)_ | Link shown to free-plan admins when all seats are used (`http(s)` or `mailto:`) |
| `ENV` | `dev` | `dev` or `prod`; production enables JSON logs and stricter config checks |
| `TRUST_PROXY` | `false` | Set `true` when behind a reverse proxy to trust `X-Forwarded-For` / `X-Real-IP` for rate limits & logs |

> **Upgrading:** `smtp://` now requires STARTTLS. If your relay does not offer it,
> use `smtps://` on port 465, or append `?tls=off` only when the relay is on a trusted
> local network. Existing queued email is retried after the upgrade.

## Make targets

| Command | What it does |
|---|---|
| `make dev` | Run the Go API on `:8080` and Vite on `:5173` (with `/api` proxy) |
| `make seed` | Insert demo users and posts if the database has no posts (refused when `ENV=prod`) |
| `make gen` | Regenerate sqlc queries (via isolated `tools/go.mod`) |
| `make test` | Go tests (`-race`), TypeScript typecheck, and Vitest |
| `make build` | Build the SPA, embed it, and produce `bin/feedback` |
| `make clean` | Remove `bin/` and `web/dist` |

## Project layout

```
cmd/server/            main + demo seeder
internal/
  config/              env → struct, validation
  httpapi/             chi router, middleware, handlers
  service/             business rules (auth, posts, votes, comments)
  store/               SQLite setup, migrations, sqlc queries, generated code
  mail/                Mailer interface: SMTP / console, async delivery
web/
  src/App.tsx          route table (wouter)
  src/router.ts        URL building, query-string helpers, safeRedirect
  src/routes/          one file per page (board, idea, roadmap, sign-in…)
  src/components/      UI primitives (Button, VoteButton, StatusBadge…)
  src/api/             fetch client, types, TanStack Query options
  src/styles/          global.css with the design tokens
  embed.go             //go:embed dist
```

## API overview

JSON over `/api`; authentication is an `HttpOnly` session cookie (the embed widget uses a short-lived bearer token instead). Scripts can use an admin-created API token: `curl -H "Authorization: Bearer wfk_…" https://feedback.example.com/api/posts`. Read-only tokens get `403 token_read_only` on writes; unknown or revoked tokens get `401 invalid_token`. Errors share one shape:

```json
{ "error": { "code": "post_closed", "message": "Voting is closed for this idea." } }
```

| Method | Path | Access | Purpose |
|---|---|---|---|
| `GET` | `/api/me` | public | Current user (or `null`) |
| `POST` | `/api/auth/magic-link` | public | Send a sign-in link (`lang` picks its language) |
| `POST` | `/api/auth/verify` | public | Consume the link `token` from the body (same browser), set session |
| `POST` | `/api/auth/verify-code` | public | Sign in with `email` + 6-digit `code` from the email (same browser) |
| `POST` | `/api/unsubscribe` | public | Opt out of status emails (`u`, `token` in the body) |
| `POST` | `/api/auth/logout` | public | Clear session |
| `POST` | `/api/auth/embed-token` | member | Short-lived bearer token for the embed widget |
| `GET` | `/api/posts` | public | List ideas (`sort=top\|new\|trending`, `status`, `statusKind`, `q`, `mine=1`, `cursor`) |
| `GET` | `/api/posts/similar` | public | Similar ideas by title (`q`) |
| `GET` | `/api/posts/{id}` | public | Idea detail |
| `GET` | `/api/posts/{id}/comments` | public | Comments |
| `GET` | `/api/roadmap` | public* | Ideas grouped by roadmap status |
| `GET` | `/api/changelog` | public* | Published shipped ideas, newest first |
| `GET` | `/api/categories` | public* | Topic categories |
| `GET` | `/api/statuses` | public* | Named statuses with their stage and idea count |
| `GET` | `/api/attachments/{id}` | public* | Stream attached image |
| `POST` | `/api/attachments` | member | Upload PNG/JPEG/GIF image (`X-Requested-With: fetch`) |
| `DELETE` | `/api/attachments/{id}` | member | Delete unattached/own image |
| `PATCH` | `/api/me` | member | Set display name, email preference (`notify`) and/or `lang` (`en` / `vi`) |
| `GET` | `/api/me/activity` | member | Ideas submitted and voted on by the current user |
| `GET` | `/api/notifications` | member | In-app inbox, newest first, with unread count |
| `POST` | `/api/notifications/read` | member | Mark the current user's inbox as read |
| `POST` | `/api/posts` | member | Create an idea (admins may pass `onBehalfOfEmail`) |
| `PATCH` | `/api/posts/{id}` | member | Edit own open idea |
| `DELETE` | `/api/posts/{id}` | member | Delete own open idea (admins: any) |
| `POST` | `/api/posts/{id}/vote` | member | Toggle vote |
| `POST` | `/api/posts/{id}/follow` | member | Toggle follow (get in-app/status updates without voting) |
| `POST` | `/api/posts/{id}/comments` | member | Add a comment |
| `PATCH` | `/api/comments/{id}` | member | Edit own comment within 15 minutes of posting |
| `DELETE` | `/api/comments/{id}` | member | Delete own comment (admins: any) |
| `GET` | `/api/posts/{id}/events` | admin | Decision timeline (`{events, hasMore}`; latest 100) |
| `PUT` | `/api/posts/{id}/status` | admin | Set status (slug), topic, official response; `publishChangelog: true` publishes in the same save |
| `PUT` | `/api/posts/{id}/changelog` | admin | Publish/unpublish a shipped idea in the changelog |
| `POST` | `/api/posts/{id}/merge` | admin | Merge duplicate idea into `targetId` |
| `GET` | `/api/admin/triage` | admin | Triage buckets: new, needs reply, stale, ready to announce; pass `bucket` + `cursor` for the next page |
| `GET` / `PUT` | `/api/admin/settings` | admin | Read/update workspace settings |
| `POST` | `/api/admin/webhook/test` | admin | Send a test webhook event |
| `POST` | `/api/admin/posts/bulk-status` | admin | Set one status on up to 100 ideas (`ids`, `status`); responses are kept |
| `GET` | `/api/admin/insights` | admin | 30-day counts vs the previous 30 days, 12 weekly buckets, top open and waiting ideas |
| `GET` | `/api/admin/export?kind=ideas\|comments` | admin | CSV export in the import format |
| `GET` | `/api/admin/deliveries` | admin | Queued email, recent email and webhook outcomes |
| `POST` | `/api/admin/deliveries/retry-mail` | admin | Retry queued email now |
| `POST` | `/api/admin/digest/preview` | admin | Email this week's admin summary to yourself |
| `POST` / `DELETE` | `/api/admin/logo` | admin | Upload (multipart `file`, `X-Requested-With: fetch`) or remove the workspace logo |
| `GET` / `POST` | `/api/admin/api-tokens` | admin (session) | List or create API tokens (`name`, `scope`: `read` \| `write`) |
| `DELETE` | `/api/admin/api-tokens/{id}` | admin (session) | Revoke an API token |
| `POST` / `PATCH` / `DELETE` | `/api/admin/categories` | admin | Create, update, or delete topic categories |
| `POST` | `/api/admin/statuses` | admin | Create a status in a stage |
| `PATCH` / `DELETE` | `/api/admin/statuses/{slug}` | admin | Rename a status, or delete it with `moveTo` to remap ideas |
| `POST` | `/api/admin/import/preview` | admin | Parse ideas/comments CSV; report counts, status mapping, and rows to skip |
| `POST` | `/api/admin/import` | admin | Import valid CSV rows in one transaction |
| `GET` | `/api/admin/users` | admin | List users (session only) |
| `PATCH` | `/api/admin/users/{id}/role` | admin | Promote/demote an admin (session only) |

`*` Public routes return `401` when **Private workspace** is enabled in `/admin/settings`.

`GET /healthz` is outside `/api` and reports database health. `GET /widget.js` serves the embeddable feedback button. `GET /robots.txt` and `GET /sitemap.xml` are generated; `GET /api/site/logo` serves the uploaded logo.

Frontend routes: `/` (board), `/new`, `/p/:postId`, `/roadmap`, `/changelog`, `/notifications`, `/admin` (triage), `/admin/insights`, `/admin/settings`, `/embed`, `/signin`,
`/signin/check`, `/welcome` (set display name), `/settings` (display name, email
preference), `/unsubscribed`.

## Testing

```bash
make test
```

Backend tests use real in-memory SQLite instead of mocks. The frontend runs
`tsc --noEmit` plus Vitest and Testing Library.

## Production

```bash
make build

BASE_URL=https://feedback.example.com \
SESSION_SECRET="$(openssl rand -hex 32)" \
SMTP_URL='smtp://user:pass@smtp.example.com:587?from=Feedback%20<hello@example.com>' \
ADMIN_EMAIL=you@example.com \
ENV=prod \
./bin/feedback
```

The binary serves both the API and the embedded SPA on one port. Point your reverse proxy
at it and use `GET /healthz` for health checks. `ENV=prod` also requires
`SESSION_SECRET` and `SMTP_URL`, and switches logs to JSON.

### Docker

```bash
DOCKER_BUILDKIT=1 docker build -t wada-feedback .
docker run --rm -p 8080:8080 -v wada-feedback-data:/data \
  -e BASE_URL=https://feedback.example.com \
  -e SESSION_SECRET="$(openssl rand -hex 32)" \
  -e SMTP_URL='smtp://user:pass@smtp.example.com:587?from=Feedback%20<hello@example.com>' \
  -e ADMIN_EMAIL=you@example.com \
  wada-feedback
```

The image is multi-stage (`node:26-alpine` → `golang:1.27-alpine` →
`distroless/static`). It defaults to `DATABASE_PATH=/data/feedback.db`; mount a volume at
`/data` to persist data. Back up the whole `/data` volume (database **and** uploads) plus the
tenant `.env`; [deploy/README.md](deploy/README.md) has the commands.

The app runs as a nonroot user. Fresh volumes are writable when the image is built with
BuildKit; if you reuse a volume created by an older image, hand it over once:

```bash
docker run --rm -v wada-feedback-data:/data alpine chown -R 65532:65532 /data
```

### Hosting several teams

Each team gets an isolated instance and domain; there is no multi-tenancy. Run
`deploy/provision.sh` to write a tenant directory with a generated session secret, `.env`,
and compose file, then start it behind a reverse proxy. See
[deploy/README.md](deploy/README.md) for provisioning, the free-plan seat limit, upgrades,
and backups.
