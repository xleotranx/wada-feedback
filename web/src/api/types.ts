// Mirrors the Go DTOs in internal/service.
import type { Lang } from '../i18n'

export const STATUSES = ['open', 'planned', 'in_progress', 'done', 'declined'] as const
export type Status = (typeof STATUSES)[number]

export const isStatus = (v: unknown): v is Status =>
  typeof v === 'string' && (STATUSES as readonly string[]).includes(v)

export const isClosed = (s: Status) => s === 'done' || s === 'declined'

export interface User {
  id: number
  email: string
  name: string
  isAdmin: boolean
  notify: boolean
  /** Account language for emails; the UI itself follows the device setting. */
  lang?: Lang
}

export interface Author {
  id: number
  name: string
  isAdmin?: boolean
}

export interface Category {
  id: number
  slug: string
  name: string
  position?: number
}

export interface Attachment {
  id: number
  url: string
  mime: string
  width: number
  height: number
  size: number
}

export interface PostRef {
  id: number
  slug: string
  title: string
}

export interface Post {
  id: number
  slug: string
  title: string
  body?: string
  status: Status
  category?: Category
  mergedInto?: PostRef
  response?: string
  responseBy?: string
  votes: number
  comments: number
  voted: boolean
  following?: boolean
  author: Author
  attachments?: Attachment[]
  createdAt: string
  updatedAt?: string
  /** Set when an admin publishes this shipped idea on the public changelog. */
  changelogPublishedAt?: string
}

export interface PostPage {
  posts: Post[]
  nextCursor?: string
}

/** A status change returns the post plus what happened to the notification emails. */
export interface StatusResult extends Post {
  notified: number
  failed: number
}

export interface Comment {
  id: number
  postId: number
  body: string
  author: Author
  attachments?: Attachment[]
  createdAt: string
}

export interface Roadmap {
  planned: Post[]
  inProgress: Post[]
  done: Post[]
}

export interface Activity {
  submitted: Post[]
  voted: Post[]
}

export interface PublicSite {
  siteName: string
  heroTitle?: string
  heroLead?: string
  privateBoard: boolean
  categories: Category[]
}

export interface Me {
  user: User | null
  siteName: string
  site?: PublicSite
}

export interface AdminSettings {
  siteName: string
  heroTitle: string
  heroLead: string
  webhookUrl: string
  webhookSecretSet: boolean
  notifyAdminsNewPost: boolean
  privateBoard: boolean
  allowedDomains: string
  embedOrigins: string
}

export interface AdminUser {
  id: number
  email: string
  name: string
  isAdmin: boolean
  createdAt: string
}

export interface BoardSearch {
  sort?: 'top' | 'new'
  status?: Status
  category?: string
  q?: string
}

export interface VoteResult {
  voted: boolean
  votes: number
}

export interface FollowResult {
  following: boolean
}

export interface Notification {
  id: number
  kind: 'status' | 'comment'
  status?: Status
  postId: number
  postSlug: string
  postTitle: string
  commentId?: number
  commentBody?: string
  commentAuthor?: string
  read: boolean
  createdAt: string
}

export interface NotificationPage {
  notifications: Notification[]
  unread: number
}
