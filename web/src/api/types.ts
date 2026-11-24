// Mirrors the Go DTOs in internal/service.

export const STATUSES = ['open', 'planned', 'in_progress', 'done', 'declined'] as const
export type Status = (typeof STATUSES)[number]

export const isStatus = (v: unknown): v is Status =>
  typeof v === 'string' && (STATUSES as readonly string[]).includes(v)

export const isClosed = (s: Status) => s === 'done' || s === 'declined'

export const STATUS_LABEL: Record<Status, string> = {
  open: 'Open',
  planned: 'Planned',
  in_progress: 'In progress',
  done: 'Done',
  declined: 'Declined',
}

export interface User {
  id: number
  email: string
  name: string
  isAdmin: boolean
  notify: boolean
}

export interface Author {
  id: number
  name: string
  isAdmin?: boolean
}

export interface Post {
  id: number
  slug: string
  title: string
  body?: string
  status: Status
  response?: string
  responseBy?: string
  votes: number
  comments: number
  voted: boolean
  author: Author
  createdAt: string
  updatedAt?: string
}

export interface PostPage {
  posts: Post[]
  nextCursor?: string
}

export interface Comment {
  id: number
  postId: number
  body: string
  author: Author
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

export interface Me {
  user: User | null
  siteName: string
}

export interface BoardSearch {
  sort?: 'top' | 'new'
  status?: Status
  q?: string
}

export interface VoteResult {
  voted: boolean
  votes: number
}
