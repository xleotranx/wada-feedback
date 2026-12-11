# Tear models

Model tests that drive a real `wada-feedback` server through its HTTP API. Each
trial starts a fresh server with a fresh SQLite file. Four users (alice, bob,
carol, admin boss) are inserted behind the email flow; every modelled action is
a real HTTP request.

## Run

```sh
cd test/tear
npm install
npm test                 # all models, 50 trials each
npx tear test votes.tear.ts --runs 200
npx tear test triage.tear.ts --test triage-buckets --replay tpbt1_...
```

`go` and `bun` must be on PATH. The server binary is built from `cmd/server`
into the repo's gitignored `bin/feedback-tear` before the first trial. Set
`TEAR_APP_BIN` to reuse a prebuilt binary instead.

## Models

| File | Invariant |
|---|---|
| `votes.tear.ts` | A live idea's vote total equals the users whose own `voted` flag is set; merges copy votes, unvotes remove them, merged sources are hidden and unpublished; activity matches the board. |
| `triage.tear.ts` | Every live idea appears in exactly the triage bucket its status, response and comment count promise, and bucket counts agree. |
| `notifications.tear.ts` | Status changes, publishes and comments notify exactly the author, voters, followers (and earlier commenters), never the actor; unread counts are truthful. |
| `submission.tear.ts` | Repeating a create with the same submission id, including concurrently, returns the original post and never creates a duplicate. |
| `comments.tear.ts` | The comment count equals the listed comments through create, edit and delete; member and admin permissions hold. |
| `visibility.tear.ts` | Anonymous posts, sitemap and robots all follow the private-board setting, with no stale public cache. |
| `following.tear.ts` | The board list and the idea detail report the same follow state for every viewer. |
