// Every status change, changelog publish and comment must reach exactly the
// people the app itself shows as attached to the idea: its author, its voters,
// its followers (and, for comments, earlier commenters), never the actor.
// State stores only the notification IDs already seen, so new ones can be
// attributed to the action that made them.
import { assert, choice, expect, test, type Choice } from "@anomaly/tear/mbt";
import { feedbackHost, USERS, type Act, type Reply, type UserKey } from "./support";

const ID: Record<UserKey, number> = { alice: 1, bob: 2, carol: 3, boss: 4 };
const COMMENTERS: UserKey[] = ["alice", "bob", "carol"];

interface State {
  seen: Record<UserKey, number>;
}

const nextStatus = (kind: string): Act | undefined => {
  if (kind === "open") return { op: "status", postId: 0, statusKind: "planned", response: "" };
  if (kind === "planned") return { op: "status", postId: 0, statusKind: "in_progress", response: "" };
  if (kind === "in_progress") return { op: "status", postId: 0, statusKind: "done", response: "Shipped." };
  if (kind === "done") return { op: "status", postId: 0, statusKind: "open", response: "" };
  return { op: "status", postId: 0, statusKind: "open", response: "" };
};

export default test<Act, State, { board: typeof feedbackHost }>({
  id: "notification-audience",
  description: "a notification reaches each subscriber and the actor, exactly once, with a truthful unread count",
  maxSteps: 12,
  hosts: { board: feedbackHost },
  state: () => ({ seen: { alice: 0, bob: 0, carol: 0, boss: 0 } }),
  choices(w): Choice<Act>[] {
    const posts = w.snapshots.board.details.filter((p) => p.mergedInto === 0);
    const out: Choice<Act>[] = [];
    for (const p of posts) {
      for (const user of USERS) {
        const row = w.snapshots.board.users[user].find((x) => x.id === p.id);
        out.push(choice({ op: "follow", user, postId: p.id }, 1));
        if (row && !row.voted && p.statusKind !== "done" && p.statusKind !== "declined") {
          out.push(choice({ op: "vote", user, postId: p.id }, 2));
        }
      }
      for (const user of COMMENTERS) out.push(choice({ op: "comment", user, postId: p.id, body: "Question " + user }, 2));
      const s = nextStatus(p.statusKind);
      if (s) out.push(choice({ ...s, postId: p.id }, 1));
      if (p.statusKind === "done" && p.response !== "" && !p.changelog) {
        out.push(choice({ op: "publish", postId: p.id, published: true }, 2));
      }
      if (p.changelog) out.push(choice({ op: "publish", postId: p.id, published: false }, 1));
    }
    if (posts.length >= 2) out.push(choice({ op: "merge", source: posts[1].id, target: posts[0].id }, 1));
    for (const user of USERS) out.push(choice({ op: "markRead", user }, 2));
    return out;
  },
  act(w, action) {
    w.hosts.board.send(action);
  },
  reply(w, sent, raw) {
    const r = raw as Reply;
    assert(r.code < 500, "no-server-error", `${sent.action.op} failed with ${r.code}: ${r.error ?? ""}`);
    const snap = w.snapshots.board;
    const a = sent.action;
    const notifying =
      (a.op === "comment" && r.code === 201) ||
      (a.op === "status" && r.code === 200) ||
      (a.op === "publish" && a.published && r.code === 200);
    if (notifying) {
      const d = snap.details.find((p) => p.id === a.postId);
      if (d) {
        const audience = new Set<number>([d.authorId]);
        for (const user of USERS) {
          const row = snap.users[user].find((p) => p.id === a.postId);
          const follows = snap.following[user].includes(a.postId);
          const attached = a.op === "comment" ? d.commenterIds.includes(ID[user]) || follows : Boolean(row?.voted) || follows;
          if (attached) audience.add(ID[user]);
        }
        audience.delete(ID[a.op === "comment" ? a.user : "boss"]);
        const kind = a.op === "comment" ? "comment" : "status";
        for (const user of USERS) {
          const fresh = snap.inbox[user].notifications.filter(
            (n) => n.id > w.state.seen[user] && n.postId === a.postId && n.kind === kind,
          );
          expect(fresh.length, `audience-${a.op}-${user}`).toEqual(audience.has(ID[user]) ? 1 : 0);
        }
      }
    }
    for (const user of USERS) {
      for (const n of snap.inbox[user].notifications) w.state.seen[user] = Math.max(w.state.seen[user], n.id);
    }
  },
  check(w) {
    const inbox = w.snapshots.board.inbox;
    for (const user of USERS) {
      expect(inbox[user].unread, `unread-${user}`).toEqual(inbox[user].notifications.filter((n) => !n.read).length);
    }
  },
});
