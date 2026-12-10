import type { Lang } from '../i18n'

export const STATUS_KINDS = ['open', 'planned', 'in_progress', 'done', 'declined'] as const
export type StatusKind = (typeof STATUS_KINDS)[number]
export type Status = string
export const isStatusKind = (v: unknown): v is StatusKind => typeof v === 'string' && (STATUS_KINDS as readonly string[]).includes(v)
export const isStatus = (v: unknown): v is Status => typeof v === 'string' && v.trim().length > 0

export interface StatusDef { slug: string; name: string; kind: StatusKind; position: number; postCount: number }
export const DEFAULT_STATUSES: StatusDef[] = STATUS_KINDS.map((kind, position) => ({ slug: kind, name: '', kind, position, postCount: 0 }))
export const isClosed = (status: Status, kind?: StatusKind) => { const k = kind ?? (isStatusKind(status) ? status : undefined); return k === 'done' || k === 'declined' }

export interface User { id: number; email: string; name: string; isAdmin: boolean; notify: boolean; lang?: Lang }
export interface Author { id: number; name: string; isAdmin?: boolean }
export interface Category { id: number; slug: string; name: string; position?: number }
export interface Attachment { id: number; url: string; mime: string; width: number; height: number; size: number }
export interface PostRef { id: number; slug: string; title: string }

export interface Post {
  id: number; slug: string; title: string; body?: string; status: Status; statusName?: string; statusKind?: StatusKind
  category?: Category; mergedInto?: PostRef; response?: string; responseBy?: string; votes: number; comments: number
  voted: boolean; following?: boolean; author: Author; attachments?: Attachment[]; createdAt: string; updatedAt?: string; changelogPublishedAt?: string
}

export interface ChangelogPage { posts: Post[]; hasMore: boolean }
export interface PostPage { posts: Post[]; nextCursor?: string }
export interface PostEvent {
  id: number
  kind: 'created' | 'status' | 'status_moved' | 'response' | 'response_cleared' | 'merge' | 'changelog'
  fromStatus?: string; fromKind?: StatusKind
  toStatus?: string; toKind?: StatusKind
  actorName?: string; createdAt: string
}
export interface PostEventPage { events: PostEvent[]; hasMore: boolean }
export interface StatusResult extends Post { notified: number; failed: number; changelogPublished: boolean }

export interface ImportReport {
  ideas: number; comments: number; skipped: number; statusCounts: Record<string, number>
  unknownStatuses?: Record<string, number>; newCategories?: string[]; warnings?: string[]; errors?: string[]
  categoriesCreated?: number; usersCreated?: number
}

export type TriageBucketKey = 'new' | 'needsReply' | 'stale' | 'ready'
export interface TriageBucket { count: number; posts: Post[]; next?: string }
export interface Comment { id: number; postId: number; body: string; author: Author; attachments?: Attachment[]; createdAt: string; editedAt?: string }
export const COMMENT_EDIT_WINDOW_MS = 15 * 60 * 1000
export interface CommentPage { comments: Comment[]; next?: string }
export interface Roadmap { planned: Post[]; inProgress: Post[]; done: Post[]; declined?: Post[]; counts?: { planned: number; inProgress: number; done: number; declined?: number } }
export interface Activity { submitted: Post[]; voted: Post[] }
export interface PublicSite { siteName: string; heroTitle?: string; heroLead?: string; privateBoard: boolean; accentColor?: string; logoUrl?: string; categories: Category[]; statuses?: StatusDef[] }
export interface Me { user: User | null; siteName: string; site?: PublicSite }

export interface AdminSettings {
  siteName: string; heroTitle: string; heroLead: string; webhookUrl: string; webhookSecretSet: boolean
  notifyAdminsNewPost: boolean; privateBoard: boolean; allowedDomains: string; embedOrigins: string; version: string
  plan: 'standard' | 'free'; adminLimit: number; upgradeUrl?: string; mailFailed: number; weeklyDigest: boolean; accentColor: string; logoUrl: string
}

export interface MailAttempt { at: string; to: string; subject: string; ok: boolean; error?: string; attempt: number }
export interface QueuedMail { id: number; to: string; subject: string; attempts: number; lastError?: string; nextAttemptAt: string; createdAt: string }
export interface WebhookDelivery { at: string; event: string; host: string; ok: boolean; error?: string; attempts: number }
export interface Deliveries { mailQueue: QueuedMail[]; mailRecent: MailAttempt[]; webhooks: WebhookDelivery[]; mailTracked: boolean; webhookTracked: boolean }
export interface AdminUser { id: number; email: string; name: string; isAdmin: boolean; createdAt: string }
export interface BoardSearch { sort?: 'top' | 'new' | 'trending'; mine?: '1'; status?: Status; statusKind?: StatusKind; category?: string; q?: string }
export interface VoteResult { voted: boolean; votes: number }
export interface FollowResult { following: boolean }
export interface Notification {
  id: number; kind: 'status' | 'comment'; status?: Status; statusName?: string; statusKind?: StatusKind
  postId: number; postSlug: string; postTitle: string; commentId?: number; commentBody?: string; commentAuthor?: string; read: boolean; createdAt: string
}
export interface NotificationPage { notifications: Notification[]; unread: number; next?: string }
export interface InsightCounts { ideas: number; votes: number; comments: number; members: number }
export interface Insights {
  current: InsightCounts; previous: InsightCounts; weekStarts: string[]; weeklyVotes: number[]; weeklyIdeas: number[]
  topOpen: Post[] | null; waiting: Post[] | null
  responseMedianHours: number; responseSamples: number; shipMedianDays: number; shipSamples: number
}
export interface ApiToken { id: number; name: string; prefix: string; scope: 'read' | 'write'; createdBy: string; createdAt: string; lastUsedAt?: string }
export interface CreatedApiToken extends ApiToken { token: string }
