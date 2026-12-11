// The app reports each viewer's own vote, so the invariant needs no shadow
// state: a live post's vote total must equal the number of tracked users whose
// `voted` flag is true. Merges copy votes, toggles remove them, closing locks
// them; every path must keep the two in step.
import { assert, choice, expect, test, type Choice } from "@anomaly/tear/mbt";
import { feedbackHost, USERS, type Act, type Reply } from "./support";

function closed(kind: string): boolean {
  return kind === "done" || kind === "declined";
}

export default test<Act, undefined, { board: typeof feedbackHost }>({
  id: "votes-vs-voters",
  description: "vote total always equals the number of users whose own voted flag is set",
  maxSteps: 12,
  concurrency: 2,
  hosts: { board: feedbackHost },
  choices(w): Choice<Act>[] {
    const posts = w.snapshots.board.users.alice;
    const out: Choice<Act>[] = [];
    for (const p of posts) {
      if (!closed(p.statusKind)) {
        for (const user of USERS) out.push(choice({ op: "vote", user, postId: p.id }, 3));
      }
    }
    for (const p of posts) {
      out.push(
        choice(
          closed(p.statusKind)
            ? { op: "status", postId: p.id, statusKind: "open", response: "" }
            : { op: "status", postId: p.id, statusKind: "done", response: "Shipped." },
          1,
        ),
      );
    }
    if (posts.length >= 2) out.push(choice({ op: "merge", source: posts[1].id, target: posts[0].id }, 1));
    for (const p of posts) out.push(choice({ op: "delete", postId: p.id }, 1));
    return out;
  },
  act(w, action) {
    w.hosts.board.send(action);
  },
  reply(w, sent, raw) {
    const r = raw as Reply;
    assert(r.code < 500, "no-server-error", `${sent.action.op} failed with ${r.code}: ${r.error ?? ""}`);
  },
  check(w) {
    const snap = w.snapshots.board;
    const posts = snap.users.alice;
    const ids = posts.map((p) => p.id);
    for (const user of USERS) {
      expect(snap.users[user].map((p) => p.id), `same-board-${user}`).toEqual(ids);
    }
    const voters = ids.map((id) => USERS.filter((u) => snap.users[u].find((p) => p.id === id)?.voted).length);
    expect(
      ids.map((id, i) => ({ id, votes: posts[i].votes })),
      "votes-match-voters",
    ).toEqual(ids.map((id, i) => ({ id, votes: voters[i] })));
    const live = snap.details.filter((p) => p.mergedInto === 0);
    for (const [slug, count] of Object.entries(snap.statuses)) {
      expect(count, `status-count-${slug}`).toEqual(live.filter((p) => p.status === slug).length);
    }
    const sort = (xs: number[]) => [...xs].sort((a, b) => a - b);
    for (const source of snap.details.filter((p) => p.mergedInto !== 0)) {
      const target = snap.details.find((p) => p.id === source.mergedInto);
      assert(target !== undefined, "merge-target-exists", `merged ${source.id} points at missing ${source.mergedInto}`);
      assert(target!.mergedInto === 0, "merge-target-live", `merged ${source.id} points at merged ${target!.id}`);
      assert(!ids.includes(source.id), "merged-source-hidden", `merged ${source.id} is still on the board`);
      assert(!source.changelog, "merged-source-unpublished", `merged ${source.id} is still in the changelog`);
      for (const user of USERS) {
        if (source.voted[user]) {
          assert(target!.voted[user], "merge-copies-votes", `${user} voted on ${source.id} but not on target ${target!.id}`);
        }
      }
    }
    for (const user of USERS) {
      const voted = snap.users[user].filter((p) => p.voted).map((p) => p.id);
      expect(sort(snap.activity[user].voted), `activity-voted-${user}`).toEqual(sort(voted));
      const submitted = posts.filter((p) => p.authorName === user[0].toUpperCase() + user.slice(1)).map((p) => p.id);
      expect(sort(snap.activity[user].submitted), `activity-submitted-${user}`).toEqual(sort(submitted));
    }
  },
});
