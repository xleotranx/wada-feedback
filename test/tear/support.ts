// Starts a fresh wada-feedback server per trial and talks to its real HTTP API.
// Users are seeded directly into SQLite only to skip the email sign-in flow;
// every model action below goes through the app.
import { Database } from "bun:sqlite";
import { createHmac } from "node:crypto";
import { existsSync, mkdirSync, rmSync } from "node:fs";
import { join } from "node:path";
import { host } from "@anomaly/tear/mbt";

const ROOT = new URL("../../", import.meta.url).pathname;
// One build per test process: tear runs model files in parallel, so a shared
// output path would race between go build and the server spawn. Keep the
// binary on the workspace disk, not the small tmpfs.
const BIN = process.env.TEAR_APP_BIN || join(ROOT, "bin", `feedback-tear-${process.pid}`);
const OWN_BIN = !process.env.TEAR_APP_BIN;
const SECRET = "tear-harness-secret-0123456789abcdef0123456789abcdef";

export const USERS = ["alice", "bob", "carol", "boss"] as const;
export type UserKey = (typeof USERS)[number];

const EMAILS: Record<UserKey, string> = {
  alice: "alice@example.com",
  bob: "bob@example.com",
  carol: "carol@example.com",
  boss: "boss@example.com",
};

export interface Server {
  proc: ReturnType<typeof Bun.spawn>;
  base: string;
  dir: string;
  tokens: Record<UserKey, string>;
  calls: number;
}

let built: Promise<void> | undefined;
function ensureBinary(): Promise<void> {
  if (process.env.TEAR_APP_BIN) {
    if (!existsSync(BIN)) throw new Error(`TEAR_APP_BIN does not exist: ${BIN}`);
    return Promise.resolve();
  }
  built ??= (async () => {
    const r = Bun.spawnSync(["go", "build", "-o", BIN, "./cmd/server"], { cwd: ROOT });
    if (r.exitCode !== 0) throw new Error("go build failed: " + r.stderr.toString());
  })();
  return built;
}

async function freePort(): Promise<number> {
  const s = Bun.serve({ hostname: "127.0.0.1", port: 0, fetch: () => new Response("") });
  const port = s.port;
  s.stop(true);
  return port;
}

const children = new Set<ReturnType<typeof Bun.spawn>>();
process.on("exit", () => {
  for (const p of children) p.kill();
  if (OWN_BIN) rmSync(BIN, { force: true });
});

function sessionHash(token: string): string {
  return createHmac("sha256", SECRET).update(token).digest("hex");
}

let appSeq = 0;
export async function startServer(baseDir: string): Promise<Server> {
  await ensureBinary();
  // tear reuses ctx.dataDir across trials (it does not wipe it for a local
  // host), so give each server its own subdirectory.
  const dir = join(baseDir || "/tmp/opencode", `app-${process.pid}-${appSeq++}`);
  mkdirSync(dir, { recursive: true });
  const port = await freePort();
  const base = `http://127.0.0.1:${port}`;
  const dbPath = join(dir, "feedback.db");
  const proc = Bun.spawn([BIN], {
    cwd: ROOT,
    env: {
      ...process.env,
      ADDR: `127.0.0.1:${port}`,
      BASE_URL: base,
      DATABASE_PATH: dbPath,
      UPLOADS_DIR: join(dir, "uploads"),
      SESSION_SECRET: SECRET,
      ADMIN_EMAIL: EMAILS.boss,
      SITE_NAME: "Tear Board",
      ENV: "dev",
      TRUST_PROXY: "true",
    },
    stdout: "ignore",
    stderr: "pipe",
  });
  children.add(proc);
  const errs: string[] = [];
  void (async () => {
    for await (const chunk of proc.stderr as ReadableStream<Uint8Array>) {
      errs.push(new TextDecoder().decode(chunk));
      if (errs.join("").length > 20_000) errs.shift();
    }
  })();

  for (let i = 0; i < 300; i++) {
    if (proc.exitCode !== null) throw new Error("server exited: " + errs.join(""));
    try {
      const res = await fetch(base + "/healthz");
      if (res.ok) break;
    } catch {}
    if (i === 299) throw new Error("server did not become healthy: " + errs.join(""));
    await Bun.sleep(20);
  }

  // Deterministic tokens; the sessions are only a way past the email flow.
  const tokens = Object.fromEntries(USERS.map((u) => [u, `${u}-tear-session-000000000000000000000000`])) as Record<UserKey, string>;
  const db = new Database(dbPath);
  db.run("PRAGMA busy_timeout = 5000");
  const insertUser = db.prepare("INSERT INTO users (id, email, name, role, notify_status, lang, created_at) VALUES (?, ?, ?, ?, 1, 'en', 1767225600)");
  const insertSession = db.prepare("INSERT INTO sessions (token_hash, user_id, expires_at, created_at) VALUES (?, ?, 4102444800, 2000000000)");
  USERS.forEach((u, i) => {
    insertUser.run(i + 1, EMAILS[u], u[0].toUpperCase() + u.slice(1), u === "boss" ? "admin" : "member");
    insertSession.run(sessionHash(tokens[u]), i + 1);
  });
  db.close();

  return { proc, base, dir, tokens, calls: 0 };
}

export async function stopServer(app: Server): Promise<void> {
  children.delete(app.proc);
  app.proc.kill();
  const exited = await Promise.race([app.proc.exited.then(() => true), Bun.sleep(5000).then(() => false)]);
  if (!exited) {
    app.proc.kill("SIGKILL");
    await app.proc.exited;
  }
  rmSync(app.dir, { recursive: true, force: true });
}

export interface ApiReply {
  status: number;
  body: any;
}

export async function callAnon(app: Server, method: string, path: string): Promise<ApiReply> {
  const n = app.calls++;
  const res = await fetch(app.base + path, {
    method,
    headers: { "x-forwarded-for": `10.0.${(n >> 8) & 255}.${n & 255}` },
  });
  const text = await res.text();
  let parsed: any = null;
  if (text) {
    try {
      parsed = JSON.parse(text);
    } catch {
      parsed = text;
    }
  }
  return { status: res.status, body: parsed };
}

export async function call(app: Server, user: UserKey, method: string, path: string, body?: unknown): Promise<ApiReply> {
  const n = app.calls++;
  const headers: Record<string, string> = {
    cookie: `session=${app.tokens[user]}`,
    // Spread checks over many fake proxy IPs so the per-IP route limit does
    // not measure how chatty observe() is rather than the app under test.
    "x-forwarded-for": `10.0.${(n >> 8) & 255}.${n & 255}`,
  };
  if (method !== "GET" && method !== "HEAD") headers["content-type"] = "application/json";
  const res = await fetch(app.base + path, {
    method,
    headers,
    body: body === undefined ? undefined : JSON.stringify(body),
  });
  const text = await res.text();
  let parsed: any = null;
  if (text) {
    try {
      parsed = JSON.parse(text);
    } catch {
      parsed = text;
    }
  }
  return { status: res.status, body: parsed };
}

export interface BoardPost {
  id: number;
  title: string;
  authorName: string;
  votes: number;
  comments: number;
  statusKind: string;
  voted: boolean;
  following: boolean;
}

export interface PostDetail {
  id: number;
  authorId: number;
  status: string;
  statusKind: string;
  response: string;
  comments: number;
  commenterIds: number[];
  commentList: { id: number; authorId: number; body: string }[];
  mergedInto: number;
  voted: Record<UserKey, boolean>;
  changelog: boolean;
}

export interface Notification {
  id: number;
  kind: string;
  postId: number;
  commentId: number;
  read: boolean;
}

export interface Inbox {
  notifications: Notification[];
  unread: number;
}

export interface TriageBuckets {
  new: number[];
  needsReply: number[];
  stale: number[];
  ready: number[];
  counts: { new: number; needsReply: number; stale: number; ready: number };
}

export interface Visibility {
  privateBoard: boolean;
  anonPosts: number;
  anonSitemap: number;
  robots: string;
}

export interface Snapshot {
  users: Record<UserKey, BoardPost[]>;
  visibility: Visibility;
  activity: Record<UserKey, { submitted: number[]; voted: number[] }>;
  inbox: Record<UserKey, Inbox>;
  following: Record<UserKey, number[]>;
  details: PostDetail[];
  statuses: Record<string, number>;
  triage: TriageBuckets;
}

export type Act =
  | { op: "create"; user: UserKey; title: string; submissionId: string }
  | { op: "private"; on: boolean }
  | { op: "vote"; user: UserKey; postId: number }
  | { op: "follow"; user: UserKey; postId: number }
  | { op: "markRead"; user: UserKey }
  | { op: "comment"; user: UserKey; postId: number; body: string }
  | { op: "editComment"; user: UserKey; commentId: number; body: string }
  | { op: "deleteComment"; user: UserKey; commentId: number }
  | { op: "publish"; postId: number; published: boolean }
  | { op: "merge"; source: number; target: number }
  | { op: "delete"; postId: number }
  | { op: "status"; postId: number; statusKind: "open" | "planned" | "in_progress" | "done" | "declined"; response: string };

export type Reply =
  | { code: number; op: "create"; id?: number; error?: string }
  | { code: number; op: "private"; privateBoard?: boolean; error?: string }
  | { code: number; op: "vote"; voted?: boolean; votes?: number; error?: string }
  | { code: number; op: "follow"; following?: boolean; error?: string }
  | { code: number; op: "markRead"; unread?: number; error?: string }
  | { code: number; op: "merge"; votes?: number; error?: string }
  | { code: number; op: "delete"; error?: string }
  | { code: number; op: "comment"; id?: number; error?: string }
  | { code: number; op: "editComment"; id?: number; body?: string; error?: string }
  | { code: number; op: "deleteComment"; error?: string }
  | { code: number; op: "publish"; changelogPublishedAt?: string; error?: string }
  | { code: number; op: "status"; statusKind?: string; votes?: number; error?: string };

async function board(app: Server, user: UserKey): Promise<BoardPost[]> {
  const r = await call(app, user, "GET", "/api/posts?sort=new");
  if (r.status !== 200) throw new Error(`list posts as ${user}: ${r.status}`);
  return r.body.posts.map((p: any) => ({
    id: p.id,
    title: p.title,
    authorName: p.author.name,
    votes: p.votes,
    comments: p.comments,
    statusKind: p.statusKind,
    voted: p.voted,
    following: Boolean(p.following),
  }));
}

export const feedbackHost = host<Server, Act, Reply, Snapshot>({
  async open(ctx) {
    const app = await startServer(ctx.dataDir);
    for (const title of ["Alpha idea", "Beta idea", "Gamma idea"]) {
      const r = await call(app, "alice", "POST", "/api/posts", { title });
      if (r.status !== 201) throw new Error(`seed ${title}: ${r.status} ${JSON.stringify(r.body)}`);
    }
    return app;
  },
  async act(app, a) {
    switch (a.op) {
      case "private": {
        const cur = await call(app, "boss", "GET", "/api/admin/settings");
        if (cur.status !== 200) return { code: cur.status, op: a.op, error: cur.body?.error?.code };
        const r = await call(app, "boss", "PUT", "/api/admin/settings", { privateBoard: a.on, version: cur.body.version });
        return { code: r.status, op: a.op, privateBoard: r.body?.privateBoard, error: r.body?.error?.code };
      }
      case "create": {
        const r = await call(app, a.user, "POST", "/api/posts", { title: a.title, submissionId: a.submissionId });
        return { code: r.status, op: a.op, id: r.body?.id, error: r.body?.error?.code };
      }
      case "vote": {
        const r = await call(app, a.user, "POST", `/api/posts/${a.postId}/vote`);
        return { code: r.status, op: a.op, voted: r.body?.voted, votes: r.body?.votes, error: r.body?.error?.code };
      }
      case "follow": {
        const r = await call(app, a.user, "POST", `/api/posts/${a.postId}/follow`);
        return { code: r.status, op: a.op, following: r.body?.following, error: r.body?.error?.code };
      }
      case "markRead": {
        const r = await call(app, a.user, "POST", "/api/notifications/read");
        return { code: r.status, op: a.op, unread: r.body?.unread, error: r.body?.error?.code };
      }
      case "merge": {
        const r = await call(app, "boss", "POST", `/api/posts/${a.source}/merge`, { targetId: a.target });
        return { code: r.status, op: a.op, votes: r.body?.votes, error: r.body?.error?.code };
      }
      case "comment": {
        const r = await call(app, a.user, "POST", `/api/posts/${a.postId}/comments`, { body: a.body });
        return { code: r.status, op: a.op, id: r.body?.id, error: r.body?.error?.code };
      }
      case "editComment": {
        const r = await call(app, a.user, "PATCH", `/api/comments/${a.commentId}`, { body: a.body });
        return { code: r.status, op: a.op, id: r.body?.id, body: r.body?.body, error: r.body?.error?.code };
      }
      case "deleteComment": {
        const r = await call(app, a.user, "DELETE", `/api/comments/${a.commentId}`);
        return { code: r.status, op: a.op, error: r.body?.error?.code };
      }
      case "publish": {
        const r = await call(app, "boss", "PUT", `/api/posts/${a.postId}/changelog`, { published: a.published });
        return { code: r.status, op: a.op, changelogPublishedAt: r.body?.changelogPublishedAt, error: r.body?.error?.code };
      }
      case "delete": {
        const r = await call(app, "boss", "DELETE", `/api/posts/${a.postId}`);
        return { code: r.status, op: a.op, error: r.body?.error?.code };
      }
      case "status": {
        const r = await call(app, "boss", "PUT", `/api/posts/${a.postId}/status`, { status: a.statusKind, response: a.response });
        return { code: r.status, op: a.op, statusKind: r.body?.statusKind, votes: r.body?.votes, error: r.body?.error?.code };
      }
    }
  },
  async observe(app) {
    const users = {} as Record<UserKey, BoardPost[]>;
    for (const u of USERS) users[u] = await board(app, u);
    const inbox = {} as Record<UserKey, Inbox>;
    for (const u of USERS) {
      const r = await call(app, u, "GET", "/api/notifications");
      if (r.status !== 200) throw new Error(`notifications as ${u}: ${r.status}`);
      inbox[u] = {
        unread: r.body.unread,
        notifications: r.body.notifications.map((n: any) => ({
          id: n.id,
          kind: n.kind,
          postId: n.postId,
          commentId: n.commentId ?? 0,
          read: n.read,
        })),
      };
    }
    const activity = {} as Record<UserKey, { submitted: number[]; voted: number[] }>;
    for (const u of USERS) {
      const r = await call(app, u, "GET", "/api/me/activity");
      if (r.status !== 200) throw new Error(`activity as ${u}: ${r.status}`);
      activity[u] = {
        submitted: r.body.submitted.map((p: any) => p.id),
        voted: r.body.voted.map((p: any) => p.id),
      };
    }
    const details: PostDetail[] = [];
    const following = {} as Record<UserKey, number[]>;
    for (const u of USERS) following[u] = [];
    const known = [...new Set([1, 2, 3, ...users.alice.map((p) => p.id)])].sort((a, b) => a - b);
    for (const id of known) {
      const r = await call(app, "alice", "GET", `/api/posts/${id}`);
      if (r.status === 404) continue;
      if (r.status !== 200) throw new Error(`post ${id}: ${r.status}`);
      const c = await call(app, "alice", "GET", `/api/posts/${id}/comments`);
      if (c.status !== 200) throw new Error(`comments ${id}: ${c.status}`);
      const voted = {} as Record<UserKey, boolean>;
      for (const u of USERS) {
        const d = await call(app, u, "GET", `/api/posts/${id}`);
        if (d.status !== 200) throw new Error(`post ${id} as ${u}: ${d.status}`);
        voted[u] = Boolean(d.body.voted);
        if (d.body.following) following[u].push(id);
      }
      details.push({
        id,
        authorId: r.body.author.id,
        status: r.body.status,
        statusKind: r.body.statusKind,
        response: r.body.response ?? "",
        comments: r.body.comments,
        commenterIds: [...new Set(c.body.comments.map((x: any) => x.author.id))] as number[],
        commentList: c.body.comments.map((x: any) => ({ id: x.id, authorId: x.author.id, body: x.body })),
        mergedInto: r.body.mergedInto?.id ?? 0,
        voted,
        changelog: Boolean(r.body.changelogPublishedAt),
      });
    }
    const settings = await call(app, "boss", "GET", "/api/admin/settings");
    if (settings.status !== 200) throw new Error(`settings: ${settings.status}`);
    const anonPosts = await callAnon(app, "GET", "/api/posts?sort=new");
    const anonSitemap = await callAnon(app, "GET", "/sitemap.xml");
    const robots = await callAnon(app, "GET", "/robots.txt");
    if (robots.status !== 200) throw new Error(`robots: ${robots.status}`);
    const visibility: Visibility = {
      privateBoard: Boolean(settings.body.privateBoard),
      anonPosts: anonPosts.status,
      anonSitemap: anonSitemap.status,
      robots: String(robots.body),
    };
    const statusRes = await call(app, "alice", "GET", "/api/statuses");
    if (statusRes.status !== 200) throw new Error(`statuses: ${statusRes.status}`);
    const statuses = Object.fromEntries(statusRes.body.statuses.map((s: any) => [s.slug, s.postCount]));
    const t = await call(app, "boss", "GET", "/api/admin/triage");
    if (t.status !== 200) throw new Error(`triage: ${t.status}`);
    const ids = (b: any) => (b.posts ?? []).map((p: any) => p.id).sort((x: number, y: number) => x - y);
    return {
      users,
      visibility,
      activity,
      inbox,
      following,
      details,
      statuses,
      triage: {
        new: ids(t.body.new),
        needsReply: ids(t.body.needsReply),
        stale: ids(t.body.stale),
        ready: ids(t.body.ready),
        counts: {
          new: t.body.new?.count ?? 0,
          needsReply: t.body.needsReply?.count ?? 0,
          stale: t.body.stale?.count ?? 0,
          ready: t.body.ready?.count ?? 0,
        },
      },
    };
  },
  close(app) {
    return stopServer(app);
  },
});
