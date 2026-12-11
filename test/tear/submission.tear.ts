// A lost response invites a retry. Two creates carrying the same submission
// id, even in the same round, must resolve to one idea: retries return the
// original id and never leave a second post behind.
import { assert, choice, expect, test, type Choice } from "@anomaly/tear/mbt";
import { feedbackHost, type Act, type Reply } from "./support";

const TITLES = ["Retry me alpha", "Retry me beta", "Retry me gamma"];

interface State {
  ids: Record<string, number>;
}

export default test<Act, State, { board: typeof feedbackHost }>({
  id: "create-retry-idempotent",
  description: "repeating an idea submission, concurrently or not, returns the original post",
  maxSteps: 10,
  concurrency: 2,
  hosts: { board: feedbackHost },
  state: () => ({ ids: {} }),
  choices(): Choice<Act>[] {
    return TITLES.map((title) => choice({ op: "create", user: "alice", title, submissionId: "sub-" + title }, 3));
  },
  act(w, action) {
    w.hosts.board.send(action);
  },
  reply(w, sent, raw) {
    const r = raw as Reply;
    assert(r.code === 201, "create-created", `${sent.action.op} returned ${r.code} ${r.error ?? ""}`);
    const title = sent.action.title;
    const known = w.state.ids[title];
    if (known !== undefined) expect(r.id, "same-post-on-retry").toEqual(known);
    if (r.id !== undefined) w.state.ids[title] = r.id;
  },
  check(w) {
    const posts = w.snapshots.board.users.alice;
    const titles = posts.map((p) => p.title);
    assert(new Set(titles).size === titles.length, "one-post-per-title", `duplicate titles: ${titles.join(", ")}`);
    const ids = Object.values(w.state.ids);
    for (const id of ids) assert(posts.some((p) => p.id === id), "retried-post-exists", `post ${id} is gone`);
    expect(posts.filter((p) => ids.includes(p.id)).length, "one-board-post-per-submission").toEqual(new Set(ids).size);
    expect(posts.length, "board-count").toEqual(3 + new Set(ids).size);
  },
});
