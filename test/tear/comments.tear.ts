// Comment counters, the comment list and the board summary must agree through
// posting, editing and deleting. Authors edit/delete their own comments;
// admins may delete any and may comment on a closed idea when members cannot.
import { assert, choice, expect, test, type Choice } from "@anomaly/tear/mbt";
import { feedbackHost, type Act, type PostDetail, type Reply, type UserKey } from "./support";

const KEY: Record<number, UserKey> = { 1: "alice", 2: "bob", 3: "carol", 4: "boss" };
const MEMBERS: UserKey[] = ["alice", "bob", "carol"];
const closed = (p: PostDetail) => p.statusKind === "done" || p.statusKind === "declined";

export default test<Act, undefined, { board: typeof feedbackHost }>({
  id: "comments-count",
  description: "the comment count equals the listed comments through create, edit and delete",
  maxSteps: 14,
  concurrency: 2,
  hosts: { board: feedbackHost },
  choices(w): Choice<Act>[] {
    const posts = w.snapshots.board.details.filter((p) => p.mergedInto === 0);
    const out: Choice<Act>[] = [];
    for (const p of posts) {
      for (const user of closed(p) ? (["boss"] as UserKey[]) : MEMBERS) {
        out.push(choice({ op: "comment", user, postId: p.id, body: "A comment from " + user }, 2));
      }
      out.push(
        choice(
          closed(p)
            ? { op: "status", postId: p.id, statusKind: "open", response: "" }
            : { op: "status", postId: p.id, statusKind: "done", response: "Shipped." },
          1,
        ),
      );
      for (const c of p.commentList) {
        const author = KEY[c.authorId];
        if (author) {
          out.push(choice({ op: "editComment", user: author, commentId: c.id, body: "Edited body" }, 1));
          out.push(choice({ op: "deleteComment", user: author, commentId: c.id }, 1));
        }
        out.push(choice({ op: "deleteComment", user: "boss", commentId: c.id }, 1));
      }
    }
    return out;
  },
  act(w, action) {
    w.hosts.board.send(action);
  },
  reply(w, sent, raw) {
    const r = raw as Reply;
    assert(r.code < 500, "no-server-error", `${sent.action.op} failed with ${r.code}: ${r.error ?? ""}`);
    if (sent.action.op === "editComment" && r.code === 200) {
      expect(r.body, "edit-body").toEqual(sent.action.body);
    }
  },
  check(w) {
    const snap = w.snapshots.board;
    for (const p of snap.details) {
      expect(p.comments, `comment-count-${p.id}`).toEqual(p.commentList.length);
      const ids = p.commentList.map((c) => c.id);
      assert(new Set(ids).size === ids.length, "comment-ids-unique", `post ${p.id} repeats a comment id`);
      for (const c of p.commentList) {
        assert(c.body !== "", "comment-body", `comment ${c.id} is empty`);
        assert(KEY[c.authorId] !== undefined, "comment-author", `comment ${c.id} has unknown author ${c.authorId}`);
      }
      if (p.mergedInto === 0) {
        const row = snap.users.alice.find((x) => x.id === p.id);
        expect(row?.comments, `board-comments-${p.id}`).toEqual(p.comments);
      }
    }
  },
});
