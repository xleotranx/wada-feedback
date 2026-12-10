# Product thesis

**wada-feedback is the system of record for the customer-feedback decision loop — not an AI feedback tool.**

Every piece of feedback should have a visible decision, an owner, and a closed loop, on the customer's own server.

```
capture → decide → ship → tell
```

AI is a replaceable step inside each stage. The product owns the state, permissions, history, and delivery around it.

## What we own

| Asset | What it is | Why it survives |
|---|---|---|
| **Capture surface** | Embed widget, API, import | Distribution; it sits on the customer's site |
| **Decision record** | Status/response history, who decided, when | Accountability; a model cannot invent history |
| **Demand graph** | Votes, follows, co-votes | Priority context that grows with use |
| **Delivery graph** | Inbox, email outbox, webhooks | Closing the loop is the product promise |
| **Trust boundary** | One binary, SQLite, self-hosted, BYO model | The reason privacy-sensitive teams buy |

The weakest link today is **decide**: we store the current status and response but overwrite the history. That is the next asset to build.

## Product principles

1. **Sell the loop, not the model.** Own the state transitions and the outcome.
2. **AI drafts, humans commit.** No auto-merge, auto-status, auto-publish, or auto-send.
3. **Every AI feature degrades to manual.** If the endpoint is down, the product still works.
4. **The decision record is the moat.** Current state is table stakes; history is not copyable.
5. **One binary, one database, no new dependency** unless the product truly needs it.
6. **Measure cycle time, not AI usage.** "Drafts generated" is vanity.

## AI boundary

**Allowed:** draft, suggest, summarize, classify.

**Never:** commit, publish, merge, or send without a human.

- One provider-agnostic client, OpenAI-compatible, customer-supplied endpoint (Ollama, LM Studio, OpenAI, OpenRouter). Default off.
- No vendor proxy, no cross-customer training. Document exactly what is sent.
- Human-confirmed suggestions, undoable where possible.
- Versioned prompts and a small eval set. A vendor model must never become the architecture.

**Replaceable AI steps:** duplicate suggestions, official-response drafts, a weekly theme paragraph, natural-language search.

**Refuse to build:** a general chatbot, a standalone "AI insights" page, auto-merge/auto-status/auto-publish, sentiment dashboards, "generate the roadmap," fine-tuning or bundling a model, a vector-database dependency, and AI-generated public posts without review.

## What we refuse to build as product

Helpdesk/support suite, multi-board enterprise, mobile apps, real-time presence, per-seat billing, revenue-weighted prioritization without billing data, and integrations for their own sake. SSO/SAML is a later buyer-blocker decision. MCP only if hosted-plan demand proves it.

## Metrics that matter

- Response rate on new ideas.
- Median time to first response.
- Median time to ship.
- Share of shipped ideas with a published changelog.
- Weekly active admins.
- Merge acceptance rate (human-confirmed, not auto).

If a feature does not move one of these, it is decoration.

---

# Next slice: the decision ledger

**Status:** implemented in `00003_post_events.sql`; admin timeline in the idea controls; medians in Insights.

## Why

The database stores the current status and response, but not the transitions. We cannot answer:

- How long until a customer gets a first response?
- How long from planned to shipped?
- How often do we reverse a decline?
- Which ideas actually shipped, and when?

Those are the outcome labels that make triage and any later AI synthesis trustworthy.

## Schema

New migration `internal/store/migrations/00003_post_events.sql`:

```sql
CREATE TABLE post_events (
    id          INTEGER PRIMARY KEY,
    post_id     INTEGER NOT NULL REFERENCES posts(id) ON DELETE CASCADE,
    actor_id    INTEGER REFERENCES users(id) ON DELETE SET NULL,
    kind        TEXT NOT NULL,              -- created | status | response | merge | changelog
    from_status TEXT NOT NULL DEFAULT '',
    to_status   TEXT NOT NULL DEFAULT '',
    created_at  INTEGER NOT NULL DEFAULT (unixepoch())
);

CREATE INDEX post_events_post ON post_events (post_id, id);
```

- `status`: `from_status` → `to_status`.
- `response`: official response added or changed; status unchanged. The text is not duplicated; `posts.response` keeps the current text.
- `merge`: source merged into `posts.merged_into_id`.
- `changelog`: `to_status` is `published` or `unpublished`.
- `created`: initial status in `to_status`.

Backfill only what is accurate: one `created` event per existing post using `posts.created_at`. Do not invent status or response history.

## Write points

- `Service.CreatePost` (`internal/service/posts.go`): insert `created` with the authenticated actor.
- `Service.UpdateStatus`: insert `status` when the status slug changes and `response` when the response changes. Insert `changelog` when `publishedNow` is true.
- `Service.MergePost`: insert `merge` on the source.
- `Service.SetChangelogPublished`: insert `changelog` on an actual publish or unpublish.
- No events on no-op saves. No events for CSV imports (do not fabricate history).

## Read surface

- `GET /api/posts/{id}/events` — admin-only in v1. Returns id, kind, from/to status, actor display name, timestamp.
- Idea page: a compact "Decision history" timeline for admins. Public timeline can follow once the shape proves useful.
- Insights: add median time to first response and median time to ship. Compute durations in Go from event timestamps; do not add a median SQL function.

## Tests

- Status change, response change, merge, publish, and unpublish each write the expected event.
- No-op saves write nothing.
- Events cascade with post deletion; actor deletion leaves the event.
- Endpoint requires admin and rejects API tokens? Admin tokens are acceptable here; it is not PII-heavy.
- Metrics ignore posts without the needed event and report zero, not an error, when there is no data.

## Rollout

- Ship with the migration; old posts get only an accurate `created` event.
- Insights label the two new metrics "since decision history was enabled" until enough data exists.
- No new dependency. No change to the current status/response columns.

## Decisions made in v1

- Admin-only timeline. Public history can follow once the shape proves useful.
- No response text in `post_events`; it duplicates content and raises the privacy surface.
- Imported ideas get one accurate creation event; their imported status and response are current state, not invented decisions.
- The two speed metrics are medians over ideas with the needed event, labeled with the sample size, and survive status deletion via the event's stored stage.
- History is capped at the latest 100 events per idea, with `hasMore`; the UI says when it is truncated.
