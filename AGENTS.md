# wada-feedback

Self-hosted feedback board: one Go binary with the React SPA embedded, one SQLite file.

`README.md` is the reference — features, config, API, production. This file is only the
rules an agent needs while changing code here. Don't restate README content; read it.

## Commands

`make dev` · `make test` · `make gen` · `make build` · `make seed` — see README → Make targets.
`make test` must pass before any commit; `make gen` after editing anything under
`internal/store/queries/` or a migration.

## Where to edit

`internal/httpapi/router.go` is the map of the API; handlers stay thin.
Business rules live in `internal/service/`, never in handlers or React.
`internal/store/db/` is sqlc output — never edit by hand.
`web/src/App.tsx` is the wouter route table; there is no file-based routing, so a new page
needs both a file in `web/src/routes/` and a `<Route>` in that `<Switch>`.
`web/src/api/queries.ts` holds every react-query option; components consume it, they don't
define their own fetches. `web/src/router.ts` already has URL, return-path and redirect
helpers — reuse them instead of hand-building query strings.

Tests sit next to the package they cover (`internal/service/service_test.go`,
`web/src/app.test.tsx`); there is no separate test tree.

## Conventions

Go: handler decodes → calls `h.svc.*` → `h.error(w, r, err)`. Never build error JSON by hand.
Return `&service.Error{Kind: service.KindInvalid, Code: "snake_case", Message: "User-facing sentence."}`
— `respond.go` maps `Kind` to a status. Grep callers before changing an exported signature.

TypeScript: named exports only, no default exports. All HTTP goes through `web/src/api/`.
Styling: plain CSS + CSS Modules, values only from the tokens in `web/src/styles/global.css`
(grays, accent, spacing, type scale, radius) — no new colors or magic numbers.

## Gotchas

- **Migrations** are plain `.sql` files in `internal/store/migrations/`, applied in filename
  order and recorded in `schema_migrations`. Add `00002_*.sql` with plain `CREATE`/`ALTER`;
  no goose headers, no down migrations. Databases from the old goose runner are not
  supported: recreate the file. Do not add a compatibility bridge.
- SQLite runs on **one pooled connection** (`SetMaxOpenConns(1)`); don't raise it without
  handling `SQLITE_BUSY`.
- Mutations must send `Content-Type: application/json` — the CSRF guard rejects otherwise.
  `api/client.ts` already does it; a raw `fetch` will fail.
- `X-Forwarded-For` is ignored unless `TRUST_PROXY=true`; rate limits key on IP.
- Backend dev tools belong in `tools/go.mod`, not the root module.

## Boundaries

- No new dependencies without asking — one binary, few modules is the point.
- Never commit `feedback.db*`, `web/dist/`, `.env`, or `bin/`.
- Ask before changing the SQLite schema, the token/session flow, or `internal/service/auth.go`.
- Run `make build` too when the SPA, `web/embed.go`, or `Dockerfile` changes.
