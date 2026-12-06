# wada-feedback

`README.md` is the product reference.

Ask before changing the SQLite schema, the token/session flow, or `internal/service/auth.go`. No new dependencies without asking.

## CI

GitHub Actions is intentionally disabled. The ready-to-use workflow is parked at
`deploy/ci.yml` because the push token lacks GitHub's `workflow` scope. To enable it,
move the file to `.github/workflows/ci.yml` and push with a token that has Workflow
permission.
