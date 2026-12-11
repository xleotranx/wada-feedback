// Triage must show each live idea in exactly the bucket its visible state
// promises: new, needs reply, or ready to announce. The board and idea detail
// are the oracle; the admin queue must agree, counts included.
import { assert, choice, expect, test, type Choice } from "@anomaly/tear/mbt";
import { feedbackHost, type Act, type PostDetail } from "./support";

const closed = (p: PostDetail) => p.statusKind === "done" || p.statusKind === "declined";

export default test<Act, undefined, { board: typeof feedbackHost }>({
  id: "triage-buckets",
  description: "triage buckets and counts match the visible status, response and comments",
  maxSteps: 14,
  concurrency: 2,
  hosts: { board: feedbackHost },
  choices(w): Choice<Act>[] {
    const posts = w.snapshots.board.details;
    const out: Choice<Act>[] = [];
    for (const p of posts) {
      out.push(choice({ op: "comment", user: "bob", postId: p.id, body: "More detail please" }, 3));
      out.push(choice({ op: "status", postId: p.id, statusKind: "planned", response: "" }, 1));
      out.push(choice({ op: "status", postId: p.id, statusKind: "done", response: "Shipped." }, 1));
      out.push(choice({ op: "status", postId: p.id, statusKind: "declined", response: "" }, 1));
      if (closed(p)) out.push(choice({ op: "status", postId: p.id, statusKind: "open", response: "" }, 2));
      if (p.statusKind === "done" && p.response !== "" && p.changelog) {
        out.push(choice({ op: "publish", postId: p.id, published: false }, 1));
      }
      if (p.statusKind === "done" && p.response !== "" && !p.changelog) {
        out.push(choice({ op: "publish", postId: p.id, published: true }, 2));
      }
    }
    if (posts.length >= 2) out.push(choice({ op: "merge", source: posts[1].id, target: posts[0].id }, 1));
    for (const p of posts) out.push(choice({ op: "delete", postId: p.id }, 1));
    return out;
  },
  act(w, action) {
    w.hosts.board.send(action);
  },
  reply(w, sent, raw) {
    const r = raw as { code: number; error?: string };
    assert(r.code < 500, "no-server-error", `${sent.action.op} failed with ${r.code}: ${r.error ?? ""}`);
  },
  check(w) {
    const { details, triage } = w.snapshots.board;
    const live = details.filter((p) => p.mergedInto === 0);
    const ids = (xs: PostDetail[]) => xs.map((p) => p.id).sort((a, b) => a - b);
    const expected = {
      new: ids(live.filter((p) => p.statusKind === "open" && p.response === "" && p.comments === 0)),
      needsReply: ids(live.filter((p) => p.statusKind === "open" && p.response === "" && p.comments > 0)),
      stale: [] as number[],
      ready: ids(live.filter((p) => p.statusKind === "done" && !p.changelog)),
    };
    expect(triage.new, "triage-new").toEqual(expected.new);
    expect(triage.needsReply, "triage-needs-reply").toEqual(expected.needsReply);
    expect(triage.stale, "triage-stale").toEqual(expected.stale);
    expect(triage.ready, "triage-ready").toEqual(expected.ready);
    expect(triage.counts, "triage-counts").toEqual({
      new: expected.new.length,
      needsReply: expected.needsReply.length,
      stale: 0,
      ready: expected.ready.length,
    });
    const seen = [...triage.new, ...triage.needsReply, ...triage.stale, ...triage.ready];
    assert(new Set(seen).size === seen.length, "one-bucket-per-idea", `duplicate bucket entry in ${seen.join(",")}`);
  },
});
