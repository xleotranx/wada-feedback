// Follow state is part of the Post shape. The board list and the idea detail
// must tell a signed-in viewer the same thing; otherwise a client that trusts
// the list silently shows an idea as not followed.
import { assert, choice, expect, test, type Choice } from "@anomaly/tear/mbt";
import { feedbackHost, USERS, type Act, type Reply } from "./support";

export default test<Act, undefined, { board: typeof feedbackHost }>({
  id: "follow-state-agrees",
  description: "the board list and the idea detail report the same follow state",
  maxSteps: 6,
  hosts: { board: feedbackHost },
  choices(w): Choice<Act>[] {
    const posts = w.snapshots.board.details.filter((p) => p.mergedInto === 0);
    const out: Choice<Act>[] = [];
    for (const p of posts) for (const user of USERS) out.push(choice({ op: "follow", user, postId: p.id }, 2));
    return out;
  },
  act(w, action) {
    w.hosts.board.send(action);
  },
  reply(w, sent, raw) {
    const r = raw as Reply;
    assert(r.code < 500, "no-server-error", `${sent.action.op} failed with ${r.code} ${r.error ?? ""}`);
    if (r.code === 200) assert(typeof r.following === "boolean", "follow-answer", "follow did not return its state");
  },
  check(w) {
    const snap = w.snapshots.board;
    for (const p of snap.details.filter((x) => x.mergedInto === 0)) {
      for (const user of USERS) {
        const listed = snap.users[user].find((x) => x.id === p.id)?.following;
        const shown = snap.following[user].includes(p.id);
        expect(listed, `list-following-${user}-${p.id}`).toEqual(shown);
      }
    }
  },
});
