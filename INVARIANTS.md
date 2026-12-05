# Invariants

What this file is: the places where the code silently promises something, how
that promise is enforced, and the executable test that keeps it honest. "Proof"
below means an argument from the code for every input (usually a small pure
function). Stateful rules are checked with seeded property tests, not a formal
verifier; the counterexamples we found are listed too.

Run them with `go test ./internal/service -run TestProperty`.

## Pure functions (proofs)

| Invariant | Why it holds | Test |
|---|---|---|
| `SafeRedirect(s)` is `/`, or a same-site path that is not `//`, `/\`, or `/api/`. | The only accepted strings start with `/`; the three escaping prefixes are rejected explicitly. | `TestPropertySafeRedirect` (Go) and `safeRedirect` (Vitest) |
| `SafeRedirect` is idempotent. | Its output is always in the accepted set, so the second call returns it unchanged. | `TestPropertySafeRedirect` |
| `Slug` emits `[a-z0-9]+(-[a-z0-9]+)*`, at most 60 bytes, and is idempotent. | Only ASCII letters/digits are written, a dash is written at most once between words, edges are trimmed, and the loop stops at 60 bytes. Re-slugging a slug cannot add a character. | `TestPropertySlug` |
| `cleanText` is idempotent, trimmed, and leaves no control characters except `\n` and `\t`. | It maps controls away, trims, and none of the remaining operations can introduce a control or edge space. | `TestPropertyCleanText` |
| `cleanLine` is `cleanText` with every whitespace run collapsed; it is idempotent and contains no newline/tab. | `strings.Fields` splits on exactly those runes and `Join` writes one space. | `TestPropertyCleanText` |
| `FTSQuery(s, anyWord)` can never inject FTS5 syntax. | Terms come from `unicode.IsLetter/IsDigit` runs only, are wrapped in quotes, and get one trailing `*`; every other byte in the input is discarded. | `TestPropertyFTSQueriesAreValid` executes 500 random strings against real FTS5 |
| `dedupeIDs` drops non-positive ids, keeps first-seen order, removes duplicates, and is idempotent. | It appends only unseen positive ids to the output. | `TestPropertyDedupeIDs` |

Not proved this way: `normalizeEmail` wraps `net/mail` (an external grammar), and
`resizeBilinear` is numeric image code where a proof would be larger than the
function. Both have example-based tests.

## Stateful invariants

| Invariant | Enforced by | Test |
|---|---|---|
| `posts.vote_count == COUNT(votes)` for every post. | `CreatePost`, `ToggleVote`, `MergePost` all change the rows and the counter in one transaction. | `TestPropertyVoteCounters`, `TestPropertyMergeVoteUnion` |
| `posts.comment_count == COUNT(comments)` for every post, and never goes negative. | `CreateComment` increments; `DeleteComment` decrements only after finding the comment. | `TestPropertyCommentCounters` |
| A merge transfers the **union** of voters exactly once and leaves the target count correct. | `MergeVotes` is `INSERT OR IGNORE`, then `RecalcVoteCount`. | `TestPropertyMergeVoteUnion` |
| A merged post cannot be merged again, and no merge points at itself or forms a cycle. | `MergePost` rejects already-merged source/target and self-merge; links only point forward through the transaction. | `TestPropertyMergeVoteUnion`, `assertMergeShape` |
| Merge links stay one level deep: A→B followed by B→C repoints A at C. | `FlattenMergedInto` runs in the same transaction as every merge; `flattenMergeChains` repairs old files at startup. | `TestActivityFollowsMergeToCanonicalPost`, `TestFlattenMergeChains` |
| Deleting a canonical post removes its merged duplicates; an author cannot accidentally delete them. | `DeletePost` checks `ListMergedSourceIDs`; non-admins get `post_has_merged`, admins delete the target and its sources in one transaction. | `TestDeleteTargetCascadesMergedSources` |
| Top paging never repeats or skips a post while votes move between pages. | The cursor carries every shown id; each page is the current top among unseen posts. | `TestPropertyTopPagingNeverRepeatsOrSkips` |
| At least one admin remains. | Demoting an admin counts admins in the same transaction and rejects `<= 1`. | `TestPropertyLastAdmin` |
| A magic-link token works once; a session is invalid after logout. | `UseLoginToken` updates `used_at` under a transaction; logout deletes the hashed session. | `TestMagicLinkAndRoles` |
| An unsubscribe token is bound to one user and cannot be forged. | HMAC of `unsubscribe:<id>` with the session secret, compared with `hmac.Equal`. | `TestNotificationOptOut` |
| An attachment belongs to at most one post or comment, and a draft is visible only to its uploader/admin. | DB `CHECK`, `AttachToPost/Comment` require `uploader_id` and both parents null, `OpenAttachment` gates drafts. | `TestAttachmentsLifecycle` |
| Closed posts reject member votes/comments; merged posts reject votes/comments. | `Status.Closed()` and `merged_into_id` checks inside the write transaction. | `TestPostLifecycleAndRules`, `TestMergeOnBehalfPrivateAndDomains` |
| Activity never lists a post that the board hides. Votes follow merge chains to the canonical post; merged authored posts drop out. | `ListVotedPosts` walks `merged_into_id` recursively; `ListSubmittedPosts` filters merged rows. | `TestActivityFollowsMergeToCanonicalPost` |
| Only authors (while open) or admins can mutate an idea; only authors/admins can delete a comment. | `editablePost`, `DeleteComment`. | `TestPostLifecycleAndRules` |
| A status/comment event creates at most one in-app notification per recipient, never for the actor, and read state is per user. | Recipient queries use `DISTINCT`; the service skips `actor.ID`; `ListNotifications`/`MarkNotificationsRead` are scoped by `user_id`; post deletion cascades inbox rows. | `TestFollowAndInAppNotifications` |

## Counterexamples and assumptions

These are real limits, not aspirations. They are intentionally not hidden by a
passing test.

1. **Settings are cached per process.** The snapshot is invalidated by
   `PUT /api/admin/settings`, which is the only supported writer. Editing
   `site_settings` directly in SQLite (or from a second process) will not be
   seen until restart. This is deliberate: it removes a read on nearly every
   request.
2. **Direct SQL bypasses service invariants.** Deleting a user row directly
   cascades their comments but does not adjust the posts' `comment_count`;
   editing `vote_count` directly breaks the vote invariant. The app has no user
   deletion endpoint, and `feedback.db` is not a supported write interface.
3. **Length/status rules live in the service, not only in the schema.** Direct
   inserts can store a 200-character title or a status outside the five allowed
   values; the DB `CHECK` covers status but not text lengths.
4. **Seen-id cursors grow with the number of pages.** They are delta-encoded and
   compressed once large, but a session that pages through tens of thousands of
   posts will eventually produce a URL too large for some proxies. The cursor is
   capped at 30,000 ids (1,500 pages), below SQLite's bound-parameter limit;
   after that the server stops issuing a next cursor instead of handing back a
   token it cannot read.

## Bug-fix regression map

The git history contains both state bugs and visual/layout fixes. State bugs are
now covered by the properties above; frontend logic helpers get seeded property
tests in `web/src/properties.test.ts`. CSS and layout rules (header width, 390px
wrap, contrast, focus rings, spacing tokens) are still visual by nature and are
guarded by `tsc`, Vitest interactions, and review rather than a formal rule.

| Fix commit | Regression coverage |
|---|---|
| `1922aa5` top paging by keyset, not OFFSET | `TestTopPagingIgnoresVoteChanges`, `TestPropertyTopPagingNeverRepeatsOrSkips` |
| `0b822de` index posts by author | `posts_author` index; activity query uses it |
| `361ecf9` unsubscribe links | `TestNotificationOptOut`, `TestNotifyFlagComesFromSession` |
| `6eea4b4` roadmap Done recent + short, delivery report | `TestRoadmapDoneIsRecentAndShort`, `TestStatusChangeReportsEmailDelivery` |
| `345a815` single SQLite connection, proxy trust, mail timeouts | store/config tests; `TRUST_PROXY` is opt-in |
| `461e7e8` / `dc6dc30` goose ledger bridge | reverted; migrations from the old runner are explicitly unsupported (README/AGENTS) |
| `f0047a2` activity truncation hint | `settings` route UI; capped at 50 by `activityLimit` |
| `13b0fce`, `9da7a9a`, `2626fc1`, `732a9f0`, `6d64003`, `97a37e1` | Vitest interaction tests, frontend property tests, and `tsc`; visual rules are not property tests |

## Performance notes

The board's default `sort=top` used to let SQLite drive from `posts_merged_into`
and build a temp B-tree over every post. Pinning `posts_votes` for the
unfiltered top query changes that to an index walk that stops at the page size:
measured **38.8 ms → 0.30 ms at 50,000 posts (≈130×)** through the service
(`BenchmarkListPostsAtScale`). `site_settings` is now a process snapshot instead
of one SQLite query per read: `GetPublicSite` (which also lists categories) went
42.5 µs → 28.6 µs, and `IsPrivateBoard` is 19 ns warm. Benchmarks live in
`internal/service/bench_test.go`.

Migration `00008_post_indexes.sql` adds `(status, vote_count DESC, id DESC)`,
`(status, updated_at DESC, id DESC)`, and `(updated_at DESC, id DESC)` so the
status-filtered sorts and the unfiltered changelog stop building temp B-trees.
