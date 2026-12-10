import { infiniteQueryOptions, queryOptions, useMutation, useQueryClient, type InfiniteData, type QueryClient } from '@tanstack/react-query'
import type { Lang } from '../i18n'
import { api, ApiError } from './client'
import type {
  Activity, AdminSettings, AdminUser, ApiToken, Attachment, BoardSearch, Category, ChangelogPage,
  Comment, CommentPage, CreatedApiToken, Deliveries, FollowResult, ImportReport, Insights, Me,
  NotificationPage, Post, PostEventPage, PostPage, Roadmap, Status, StatusDef, StatusKind, StatusResult,
  TriageBucket, TriageBucketKey, VoteResult,
} from './types'

export const meQuery = queryOptions({ queryKey: ['me'], queryFn: () => api.get<Me>('/me'), staleTime: 5 * 60_000 })

export function refreshSessionOnUnauthorized(qc: QueryClient, error: unknown, queryKey?: readonly unknown[]) {
  if (error instanceof ApiError && error.status === 401 && queryKey?.[0] !== 'me') void qc.invalidateQueries({ queryKey: ['me'] })
}

export const postsQuery = (s: BoardSearch) => infiniteQueryOptions({
  queryKey: ['posts', s], queryFn: ({ pageParam }) => api.get<PostPage>('/posts', { ...s, cursor: pageParam }),
  initialPageParam: undefined as string | undefined, getNextPageParam: (last) => last.nextCursor,
})
export const postQuery = (id: number) => queryOptions({ queryKey: ['post', id], queryFn: () => api.get<Post>(`/posts/${id}`) })
export const postEventsQuery = (id: number) => queryOptions({
  queryKey: ['post-events', id], queryFn: () => api.get<PostEventPage>(`/posts/${id}/events`),
})
export const commentsQuery = (postId: number) => infiniteQueryOptions({
  queryKey: ['comments', postId], queryFn: ({ pageParam }) => api.get<CommentPage>(`/posts/${postId}/comments`, { before: pageParam }),
  initialPageParam: undefined as string | undefined, getNextPageParam: (last) => last.next,
})
export const similarQuery = (q: string) => queryOptions({
  queryKey: ['similar', q], queryFn: () => api.get<{ posts: Post[] }>('/posts/similar', { q }).then((r) => r.posts),
  enabled: q.trim().length > 3, staleTime: 30_000,
})
export const roadmapQuery = queryOptions({ queryKey: ['roadmap'], queryFn: () => api.get<Roadmap>('/roadmap') })
export const changelogQuery = queryOptions({ queryKey: ['changelog'], queryFn: () => api.get<ChangelogPage>('/changelog') })
export const notificationsQuery = infiniteQueryOptions({
  queryKey: ['notifications'], queryFn: ({ pageParam }) => api.get<NotificationPage>('/notifications', { before: pageParam }),
  initialPageParam: undefined as string | undefined, getNextPageParam: (last) => last.next,
})
export const insightsQuery = queryOptions({ queryKey: ['admin', 'insights'], queryFn: () => api.get<Insights>('/admin/insights') })
export const triageBucketQuery = (bucket: TriageBucketKey) => infiniteQueryOptions({
  queryKey: ['admin', 'triage', bucket], queryFn: ({ pageParam }) => api.get<TriageBucket>('/admin/triage', { bucket, cursor: pageParam }),
  initialPageParam: undefined as string | undefined, getNextPageParam: (last) => last.next,
})

export function toggleVoted<P extends Pick<Post, 'voted' | 'votes'>>(p: P): P {
  return { ...p, voted: !p.voted, votes: p.votes + (p.voted ? -1 : 1) }
}

type Snapshot = Array<[readonly unknown[], unknown]>

function patchPost(qc: QueryClient, id: number, fn: (p: Post) => Post) {
  const map = (p: Post) => (p.id === id ? fn(p) : p)
  qc.setQueryData<Post>(['post', id], (p) => (p ? fn(p) : p))
  qc.setQueriesData<InfiniteData<PostPage>>({ queryKey: ['posts'] }, (d) =>
    d ? { ...d, pages: d.pages.map((pg) => ({ ...pg, posts: pg.posts.map(map) })) } : d)
  qc.setQueryData<Roadmap>(['roadmap'], (r) =>
    r ? { ...r, planned: r.planned.map(map), inProgress: r.inProgress.map(map), done: r.done.map(map) } : r)
  qc.setQueryData<Activity>(['activity'], (a) => a ? { submitted: a.submitted.map(map), voted: a.voted.map(map) } : a)
  qc.setQueriesData<Post[]>({ queryKey: ['similar'] }, (ps) => ps?.map(map))
}

const inv = (qc: QueryClient, keys: readonly (readonly unknown[])[]) => keys.forEach((queryKey) => void qc.invalidateQueries({ queryKey }))

function useMut<Arg, Res>(fn: (arg: Arg) => Promise<Res>, keys: readonly (readonly unknown[])[] = [], onOk?: (qc: QueryClient, res: Res, arg: Arg) => void) {
  const qc = useQueryClient()
  return useMutation({ mutationFn: fn, onSuccess: (res, arg) => { onOk?.(qc, res, arg); inv(qc, keys) } })
}

export function useVote() {
  const qc = useQueryClient()
  return useMutation({
    scope: { id: 'vote' }, mutationFn: (id: number) => api.post<VoteResult>(`/posts/${id}/vote`),
    onMutate: async (id) => {
      const keys = [['post', id], ['posts'], ['roadmap'], ['similar'], ['activity']]
      await Promise.all(keys.map((queryKey) => qc.cancelQueries({ queryKey })))
      const snapshot: Snapshot = keys.flatMap((queryKey) => qc.getQueriesData({ queryKey }))
      patchPost(qc, id, toggleVoted)
      return { snapshot }
    },
    onError: (_e, _id, ctx) => ctx?.snapshot.forEach(([key, data]) => qc.setQueryData(key, data)),
    onSuccess: (res, id) => patchPost(qc, id, (p) => ({ ...p, ...res })),
    onSettled: (_r, _e, id) => inv(qc, [['post', id], ['posts'], ['activity']]),
  })
}

export const useToggleFollow = (id: number) => useMut<void, FollowResult>(
  () => api.post(`/posts/${id}/follow`), [], (qc, res) => qc.setQueryData<Post>(['post', id], (p) => (p ? { ...p, following: res.following } : p)),
)
export const useUploadAttachment = () => useMut((file: File) => api.upload<Attachment>('/attachments', file))
export const useDeleteAttachment = () => useMut((id: number) => api.del<void>(`/attachments/${id}`))
export const mintEmbedToken = () => api.post<{ token: string; expiresAt: number }>('/auth/embed-token', {})

export const useCreatePost = () => useMut(
  (input: { title: string; body: string; categoryId?: number | null; attachmentIds?: number[]; onBehalfOfEmail?: string; onBehalfOfName?: string; submissionId?: string }) => api.post<Post>('/posts', input),
  [['posts'], ['activity'], ['admin', 'triage']], (qc, p) => qc.setQueryData(['post', p.id], p),
)
export const useUpdatePost = (id: number) => useMut(
  (input: { title: string; body: string; categoryId?: number | null; attachmentIds?: number[] }) => api.patch<Post>(`/posts/${id}`, input),
  [['posts'], ['activity'], ['admin', 'triage']], (qc, p) => qc.setQueryData(['post', id], p),
)
export const useDeletePost = () => useMut(
  (id: number) => api.del<void>(`/posts/${id}`),
  [['posts'], ['roadmap'], ['changelog'], ['notifications'], ['activity'], ['admin', 'triage']], (qc, _r, id) => {
    qc.removeQueries({ queryKey: ['post', id] })
    qc.removeQueries({ queryKey: ['post-events', id] })
  },
)
export const useSetStatus = (id: number) => useMut(
  (input: { status: Status; response: string; categoryId?: number | null; publishChangelog?: boolean; expectedUpdatedAt?: number }) => api.put<StatusResult>(`/posts/${id}/status`, input),
  [['posts'], ['roadmap'], ['changelog'], ['activity'], ['admin', 'triage'], ['admin', 'insights'], ['post-events', id]], (qc, p) => qc.setQueryData(['post', id], p),
)
export function useRefreshPost() {
  const qc = useQueryClient()
  return (id: number) => inv(qc, [['post', id], ['roadmap'], ['admin', 'triage'], ['post-events', id]])
}
export const useSetChangelogPublished = (id: number) => useMut(
  (published: boolean) => api.put<Post>(`/posts/${id}/changelog`, { published }),
  [['changelog'], ['admin', 'triage'], ['admin', 'insights'], ['post-events', id]], (qc, p) => qc.setQueryData(['post', id], p),
)
export const useMergePost = (id: number) => useMut(
  (targetId: number) => api.post<Post>(`/posts/${id}/merge`, { targetId }),
  [['posts'], ['roadmap'], ['changelog'], ['activity'], ['admin', 'triage'], ['admin', 'insights'], ['post-events', id]], (qc, p, tid) => { qc.setQueryData(['post', id], p); void qc.invalidateQueries({ queryKey: ['post', tid] }) },
)

const mapComments = (qc: QueryClient, postId: number, fn: (cs: Comment[]) => Comment[]) =>
  qc.setQueryData<InfiniteData<CommentPage>>(['comments', postId], (d) =>
    d ? { ...d, pages: d.pages.map((pg) => ({ ...pg, comments: fn(pg.comments) })) } : d)

export const useCreateComment = (postId: number) => useMut(
  (input: { body: string; attachmentIds?: number[] }) => api.post<Comment>(`/posts/${postId}/comments`, input),
  [['admin', 'triage']],
  (qc, c) => {
    qc.setQueryData<InfiniteData<CommentPage>>(['comments', postId], (d) =>
      d?.pages[0] ? { ...d, pages: [{ ...d.pages[0], comments: [...d.pages[0].comments, c] }, ...d.pages.slice(1)] } : d)
    patchPost(qc, postId, (p) => ({ ...p, comments: p.comments + 1 }))
  },
)
export const useEditComment = (postId: number) => useMut(
  ({ id, body }: { id: number; body: string }) => api.patch<Comment>(`/comments/${id}`, { body }),
  [], (qc, next) => mapComments(qc, postId, (cs) => cs.map((c) => (c.id === next.id ? next : c))),
)
export const useDeleteComment = (postId: number) => useMut(
  (id: number) => api.del<void>(`/comments/${id}`), [['notifications'], ['admin', 'triage']],
  (qc, _r, id) => {
    mapComments(qc, postId, (cs) => cs.filter((c) => c.id !== id))
    patchPost(qc, postId, (p) => ({ ...p, comments: Math.max(0, p.comments - 1) }))
  },
)

export const useMarkNotificationsRead = () => useMut<void, { unread: number }>(
  () => api.post('/notifications/read'), [],
  (qc) => qc.setQueryData<InfiniteData<NotificationPage>>(['notifications'], (d) =>
    d ? { ...d, pages: d.pages.map((pg) => ({ ...pg, unread: 0, notifications: pg.notifications.map((n) => ({ ...n, read: true })) })) } : d),
)
export const useRequestLink = () => useMut((input: { email: string; redirect?: string; lang?: Lang }) => api.post<{ ok: boolean }>('/auth/magic-link', input))
export const useUpdateMe = () => useMut(
  (input: { name?: string; notify?: boolean; lang?: Lang }) => api.patch<Me>('/me', input),
  [['activity'], ['posts']], (qc, me) => qc.setQueryData(['me'], me),
)
export const useLogout = () => useMut<void, { ok: boolean }>(() => api.post('/auth/logout'), [], (qc) => qc.clear())
export const useLogoutAll = () => useMut<void, { ok: boolean }>(() => api.post('/auth/logout-all'), [], (qc) => qc.clear())

export const adminSettingsQuery = queryOptions({ queryKey: ['admin', 'settings'], queryFn: () => api.get<AdminSettings>('/admin/settings') })
export function useUpdateAdminSettings() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: (input: Partial<AdminSettings> & { webhookSecret?: string }) => api.put<AdminSettings>('/admin/settings', input),
    onSuccess: (st) => { qc.setQueryData(['admin', 'settings'], st); void qc.invalidateQueries({ queryKey: ['me'] }) },
    onError: (err) => { if (err instanceof ApiError && err.status === 409) void qc.invalidateQueries({ queryKey: ['admin', 'settings'] }) },
  })
}
export const deliveriesQuery = queryOptions({ queryKey: ['admin', 'deliveries'], queryFn: () => api.get<Deliveries>('/admin/deliveries') })
export const useRetryMail = () => useMut<void, { retried: number }>(() => api.post('/admin/deliveries/retry-mail'), [['admin', 'deliveries']])
export const useSendDigestPreview = () => useMut<void, { ok: boolean }>(() => api.post('/admin/digest/preview'), [['admin', 'deliveries']])
export function useVerifyCode() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: (input: { email: string; code: string; redirect: string }) => api.post<{ redirect: string }>('/auth/verify-code', input),
    onSuccess: async () => {
      await qc.refetchQueries({ queryKey: ['me'] })
      void qc.invalidateQueries({ predicate: (q) => q.queryKey[0] !== 'me' })
    },
  })
}
export const verifyAuthToken = (input: { token: string; redirect: string }) => api.post<{ redirect: string }>('/auth/verify', input)
export const confirmUnsubscribe = (input: { u: number; token: string }) => api.post<{ ok: boolean }>('/unsubscribe', input)
export const useSetLogo = () => useMut(
  (file: File | null) => file ? api.upload<AdminSettings>('/admin/logo', file) : api.del<AdminSettings>('/admin/logo'),
  [['me']], (qc, st) => qc.setQueryData(['admin', 'settings'], st),
)
export const apiTokensQuery = queryOptions({ queryKey: ['admin', 'api-tokens'], queryFn: () => api.get<{ tokens: ApiToken[] }>('/admin/api-tokens') })
export const useCreateApiToken = () => useMut((input: { name: string; scope: 'read' | 'write' }) => api.post<CreatedApiToken>('/admin/api-tokens', input), [['admin', 'api-tokens']])
export const useRevokeApiToken = () => useMut((id: number) => api.del<void>(`/admin/api-tokens/${id}`), [['admin', 'api-tokens']])
export const useTestWebhook = () => useMut<void, { ok: boolean }>(() => api.post('/admin/webhook/test'))
export const useCreateCategory = () => useMut((name: string) => api.post<Category>('/admin/categories', { name }), [['me']])
export const useUpdateCategory = () => useMut(({ id, name, position }: { id: number; name: string; position?: number }) => api.patch<Category>(`/admin/categories/${id}`, { name, position }), [['me'], ['posts']])
export const useDeleteCategory = () => useMut((id: number) => api.del<void>(`/admin/categories/${id}`), [['me'], ['posts']])

const statusKeys = [['me'], ['posts'], ['post'], ['roadmap'], ['changelog'], ['activity'], ['admin', 'triage'], ['notifications']]
export const usePreviewImport = () => useMut((input: { ideas: string; comments: string }) => api.post<ImportReport>('/admin/import/preview', input))
export const useRunImport = () => useMut((input: { ideas: string; comments: string }) => api.post<ImportReport>('/admin/import', input), statusKeys)
export const useCreateStatus = () => useMut((input: { name: string; kind: StatusKind }) => api.post<StatusDef>('/admin/statuses', input), statusKeys)
export const useRenameStatus = () => useMut(({ slug, name }: { slug: string; name: string }) => api.patch<StatusDef>(`/admin/statuses/${slug}`, { name }), statusKeys)
export const useDeleteStatus = () => useMut(({ slug, moveTo }: { slug: string; moveTo: string }) => api.del<void>(`/admin/statuses/${slug}`, { moveTo }), statusKeys)

export const adminUsersQuery = queryOptions({ queryKey: ['admin', 'users'], queryFn: () => api.get<{ users: AdminUser[] }>('/admin/users').then((r) => r.users) })
export const useSetUserRole = () => useMut(({ id, isAdmin }: { id: number; isAdmin: boolean }) => api.patch<AdminUser>(`/admin/users/${id}/role`, { isAdmin }), [['admin', 'users'], ['me']])
export function useBulkSetStatus() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: (body: { ids: number[]; status: string }) => api.post<{ updated: number[]; failed: number[]; notified: number }>('/admin/posts/bulk-status', body),
    onSettled: () => inv(qc, [['admin', 'triage'], ['admin', 'insights'], ['posts'], ['post'], ['roadmap'], ['changelog'], ['post-events']]),
  })
}
