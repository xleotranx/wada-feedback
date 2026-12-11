// Flipping the private-board setting must close and reopen every anonymous
// surface at once. The cached public responses are the risk: a stale one would
// leak the board after the setting says it is private.
import { assert, choice, expect, test, type Choice } from "@anomaly/tear/mbt";
import { feedbackHost, type Act, type Reply } from "./support";

export default test<Act, undefined, { board: typeof feedbackHost }>({
  id: "private-board-visibility",
  description: "anonymous posts, sitemap and robots follow the private-board setting",
  maxSteps: 6,
  hosts: { board: feedbackHost },
  choices(w): Choice<Act>[] {
    return [choice({ op: "private", on: !w.snapshots.board.visibility.privateBoard }, 3)];
  },
  act(w, action) {
    w.hosts.board.send(action);
  },
  reply(w, sent, raw) {
    const r = raw as Reply;
    assert(r.code < 500, "no-server-error", `${sent.action.op} failed with ${r.code} ${r.error ?? ""}`);
    if (r.code === 200 && sent.action.op === "private") {
      expect(r.privateBoard, "setting-saved").toEqual(sent.action.on);
    }
  },
  check(w) {
    const v = w.snapshots.board.visibility;
    if (v.privateBoard) {
      expect(v.anonPosts, "anon-posts-closed").toEqual(401);
      expect(v.anonSitemap, "anon-sitemap-closed").toEqual(404);
      expect(v.robots, "robots-private").toEqual("User-agent: *\nDisallow: /\n");
    } else {
      expect(v.anonPosts, "anon-posts-open").toEqual(200);
      expect(v.anonSitemap, "anon-sitemap-open").toEqual(200);
      assert(v.robots.includes("Sitemap:"), "robots-public", v.robots);
    }
  },
});
