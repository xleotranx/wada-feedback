import {
  infiniteQueryOptions,
  queryOptions,
  useMutation,
  useQueryClient,
  type InfiniteData,
  type QueryClient,
} from '@tanstack/react-query'
import { api, ApiError } from './client'
import type { Lang } from '../i18n'
import type {
  Activity,
  ApiToken,
  CreatedApiToken,
  Deliveries,
  Insights,
  AdminSettings,
  AdminUser,
  Attachment,
  BoardSearch,
  Category,
  ChangelogPage,
  Comment,
  CommentPage,
  FollowResult,
  ImportReport,
  Me,
  NotificationPage,
  Post,
  PostPage,
  Roadmap,
  Status,
  StatusDef,
  StatusResult,
  StatusKind,
  TriageBucket,
  TriageBucketKey,
  VoteResult,
} from './types'

// ---- queries (shared by route loaders and components) ----

export const meQuery = queryOptions({
  queryKey: ['me'],
  queryFn: () => api.get<Me>('/me'),
  staleTime: 5 * 60_000,
})

/** A 401 means the cached user is stale; refetch `/me` so the header and gates catch up. */
export function refreshSessionOnUnauthorized(
  qc: QueryClient,
  error: unknown,
  queryKey?: readonly unknown[],
) {
  if (error instanceof ApiError && error.status === 401 && queryKey?.[0] !== 'me') {
    void qc.invalidateQueries({ queryKey: ['me'] })
  }
}

export const postsQuery = (s: BoardSearch) =>
  infiniteQueryOptions({
    queryKey: ['posts', s],
    queryFn: ({ pageParam }) => api.get<PostPage>('/posts', { ...s, cursor: pageParam }),
    initialPageParam: undefined as string | undefined,
    getNextPageParam: (last) => last.nextCursor,
  })

export const postQuery = (id: number) =>
  queryOptions({
    queryKey: ['post', id],
    queryFn: () => api.get<Post>(`/posts/${id}`),
  })

export const commentsQuery = (postId: number) =>
  infiniteQueryOptions({
    queryKey: ['comments', postId],
    queryFn: ({ pageParam }) => api.get<CommentPage>(`/posts/${postId}/comments`, { before: pageParam }),
    initialPageParam: undefined as string | undefined,
    getNextPageParam: (last) => last.next,
  })

export const similarQuery = (q: string) =>
  queryOptions({
    queryKey: ['similar', q],
    queryFn: () => api.get<{ posts: Post[] }>('/posts/similar', { q }).then((r) => r.posts),
    enabled: q.trim().length > 3,
    staleTime: 30_000,
  })

export const roadmapQuery = queryOptions({
  queryKey: ['roadmap'],
  queryFn: () => api.get<Roadmap>('/roadmap'),
})

export const changelogQuery = queryOptions({
  queryKey: ['changelog'],
  queryFn: () => api.get<ChangelogPage>('/changelog'),
})

export const notificationsQuery = infiniteQueryOptions({
  queryKey: ['notifications'],
  queryFn: ({ pageParam }) => api.get<NotificationPage>('/notifications', { before: pageParam }),
  initialPageParam: undefined as string | undefined,
  getNextPageParam: (last) => last.next,
})

export const activityQuery = queryOptions({
  queryKey: ['activity'],
  queryFn: () => api.get<Activity>('/me/activity'),
})

export const insightsQuery = queryOptions({
  queryKey: ['admin', 'insights'],
  queryFn: () => api.get<Insights>('/admin/insights'),
})

export const triageBucketQuery = (bucket: TriageBucketKey) =>
  infiniteQueryOptions({
    queryKey: ['admin', 'triage', bucket],
    queryFn: ({ pageParam }) => api.get<TriageBucket>('/admin/triage', { bucket, cursor: pageParam }),
    initialPageParam: undefined as string | undefined,
    getNextPageParam: (last) => last.next,
  })


// ---- voting (optimistic) ----

/** The optimistic change a vote toggle makes to a post. Pure, so it's unit-tested. */
export function toggleVoted<P extends Pick<Post, 'voted' | 'votes'>>(p: P): P {
  return { ...p, voted: !p.voted, votes: p.votes + (p.voted ? -1 : 1) }
}

type Snapshot = Array<[readonly unknown[], unknown]>

/** Applies fn to post `id` in every cache that holds it (detail, board pages, roadmap, similar, activity). */
function patchPost(qc: QueryClient, id: number, fn: (p: Post) => Post) {
  const map = (p: Post) => (p.id === id ? fn(p) : p)
  qc.setQueryData<Post>(['post', id], (p) => (p ? fn(p) : p))
  qc.setQueriesData<InfiniteData<PostPage>>({ queryKey: ['posts'] }, (d) =>
    d ? { ...d, pages: d.pages.map((pg) => ({ ...pg, posts: pg.posts.map(map) })) } : d,
  )
  qc.setQueryData<Roadmap>(['roadmap'], (r) =>
    r
      ? { ...r, planned: r.planned.map(map), inProgress: r.inProgress.map(map), done: r.done.map(map) }
      : r,
  )
  qc.setQueryData<Activity>(['activity'], (a) =>
    a ? { submitted: a.submitted.map(map), voted: a.voted.map(map) } : a,
  )
  qc.setQueriesData<Post[]>({ queryKey: ['similar'] }, (ps) => ps?.map(map))
}

export function useVote() {
  const qc = useQueryClient()
  return useMutation({
    scope: { id: 'vote' }, // serialize votes so one rollback cannot undo another
    mutationFn: (id: number) => api.post<VoteResult>(`/posts/${id}/vote`),
    onMutate: async (id) => {
      const keys = [['post', id], ['posts'], ['roadmap'], ['similar'], ['activity']]
      await Promise.all(keys.map((queryKey) => qc.cancelQueries({ queryKey })))
      const snapshot: Snapshot = keys.flatMap((queryKey) => qc.getQueriesData({ queryKey }))
      patchPost(qc, id, toggleVoted)
      return { snapshot }
    },
    onError: (_err, _id, ctx) => ctx?.snapshot.forEach(([key, data]) => qc.setQueryData(key, data)),
    onSuccess: (res, id) => patchPost(qc, id, (p) => ({ ...p, ...res })),
    onSettled: (_res, _err, id) => {
      qc.invalidateQueries({ queryKey: ['post', id] })
      qc.invalidateQueries({ queryKey: ['posts'] })
      qc.invalidateQueries({ queryKey: ['activity'] })
    },
  })
}

// ---- posts ----

export function useToggleFollow(id: number) {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: () => api.post<FollowResult>(`/posts/${id}/follow`),
    onSuccess: (res) =>
      qc.setQueryData<Post>(['post', id], (p) => (p ? { ...p, following: res.following } : p)),
  })
}

export function useUploadAttachment() {
  return useMutation({
    mutationFn: (file: File) => api.upload<Attachment>('/attachments', file),
  })
}

export function useDeleteAttachment() {
  return useMutation({
    mutationFn: (id: number) => api.del<void>(`/attachments/${id}`),
  })
}

export function mintEmbedToken() {
  return api.post<{ token: string; expiresAt: number }>('/auth/embed-token', {})
}

export function useCreatePost() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: (input: {
      title: string
      body: string
      categoryId?: number | null
      attachmentIds?: number[]
      onBehalfOfEmail?: string
      onBehalfOfName?: string
    }) => api.post<Post>('/posts', input),
    onSuccess: (p) => {
      qc.setQueryData(['post', p.id], p)
      qc.invalidateQueries({ queryKey: ['posts'] })
      qc.invalidateQueries({ queryKey: ['activity'] })
      qc.invalidateQueries({ queryKey: ['admin', 'triage'] })
    },
  })
}

export function useUpdatePost(id: number) {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: (input: { title: string; body: string; categoryId?: number | null; attachmentIds?: number[] }) =>
      api.patch<Post>(`/posts/${id}`, input),
    onSuccess: (p) => {
      qc.setQueryData(['post', id], p)
      qc.invalidateQueries({ queryKey: ['posts'] })
      qc.invalidateQueries({ queryKey: ['activity'] })
      qc.invalidateQueries({ queryKey: ['admin', 'triage'] })
    },
  })
}

export function useDeletePost() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: (id: number) => api.del<void>(`/posts/${id}`),
    onSuccess: (_r, id) => {
      qc.removeQueries({ queryKey: ['post', id] })
      qc.invalidateQueries({ queryKey: ['posts'] })
      qc.invalidateQueries({ queryKey: ['roadmap'] })
      qc.invalidateQueries({ queryKey: ['changelog'] })
      qc.invalidateQueries({ queryKey: ['notifications'] })
      qc.invalidateQueries({ queryKey: ['activity'] })
      qc.invalidateQueries({ queryKey: ['admin', 'triage'] })
    },
  })
}

export function useSetStatus(id: number) {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: (input: {
      status: Status
      response: string
      categoryId?: number | null
      publishChangelog?: boolean
      /** updatedAt (Unix seconds) the editor loaded; rejects a stale save with 409. */
      expectedUpdatedAt?: number
    }) => api.put<StatusResult>(`/posts/${id}/status`, input),
    onSuccess: (p) => {
      qc.setQueryData(['post', id], p)
      qc.invalidateQueries({ queryKey: ['posts'] })
      qc.invalidateQueries({ queryKey: ['roadmap'] })
      qc.invalidateQueries({ queryKey: ['changelog'] })
      qc.invalidateQueries({ queryKey: ['activity'] })
      qc.invalidateQueries({ queryKey: ['admin', 'triage'] })
    },
  })
}

/** Reloads a post and the roadmap after a 409 conflict. */
export function useRefreshPost() {
  const qc = useQueryClient()
  return (id: number) => {
    void qc.invalidateQueries({ queryKey: ['post', id] })
    void qc.invalidateQueries({ queryKey: ['roadmap'] })
    void qc.invalidateQueries({ queryKey: ['admin', 'triage'] })
  }
}

export function useSetChangelogPublished(id: number) {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: (published: boolean) => api.put<Post>(`/posts/${id}/changelog`, { published }),
    onSuccess: (p) => {
      qc.setQueryData(['post', id], p)
      qc.invalidateQueries({ queryKey: ['changelog'] })
      qc.invalidateQueries({ queryKey: ['admin', 'triage'] })
    },
  })
}

export function useMergePost(id: number) {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: (targetId: number) => api.post<Post>(`/posts/${id}/merge`, { targetId }),
    onSuccess: (p, targetId) => {
      qc.setQueryData(['post', id], p)
      qc.invalidateQueries({ queryKey: ['post', targetId] })
      qc.invalidateQueries({ queryKey: ['posts'] })
      qc.invalidateQueries({ queryKey: ['roadmap'] })
      qc.invalidateQueries({ queryKey: ['changelog'] })
      qc.invalidateQueries({ queryKey: ['activity'] })
      qc.invalidateQueries({ queryKey: ['admin', 'triage'] })
    },
  })
}

// ---- comments ----

export function useCreateComment(postId: number) {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: (input: { body: string; attachmentIds?: number[] }) =>
      api.post<Comment>(`/posts/${postId}/comments`, input),
    onSuccess: (c) => {
      qc.setQueryData<InfiniteData<CommentPage>>(['comments', postId], (data) => {
        const first = data?.pages[0]
        if (!data || !first) return data
        const pages = data.pages.slice()
        pages[0] = { ...first, comments: [...first.comments, c] }
        return { ...data, pages }
      })
      patchPost(qc, postId, (p) => ({ ...p, comments: p.comments + 1 }))
      qc.invalidateQueries({ queryKey: ['admin', 'triage'] })
    },
  })
}

export function useEditComment(postId: number) {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: ({ id, body }: { id: number; body: string }) => api.patch<Comment>(`/comments/${id}`, { body }),
    onSuccess: (next) => {
      qc.setQueryData<InfiniteData<CommentPage>>(['comments', postId], (data) =>
        data
          ? {
              ...data,
              pages: data.pages.map((page) => ({
                ...page,
                comments: page.comments.map((c) => (c.id === next.id ? next : c)),
              })),
            }
          : data,
      )
    },
  })
}

export function useDeleteComment(postId: number) {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: (id: number) => api.del<void>(`/comments/${id}`),
    onSuccess: (_r, id) => {
      qc.setQueryData<InfiniteData<CommentPage>>(['comments', postId], (data) =>
        data
          ? {
              ...data,
              pages: data.pages.map((page) => ({
                ...page,
                comments: page.comments.filter((c) => c.id !== id),
              })),
            }
          : data,
      )
      patchPost(qc, postId, (p) => ({ ...p, comments: Math.max(0, p.comments - 1) }))
      qc.invalidateQueries({ queryKey: ['notifications'] })
      qc.invalidateQueries({ queryKey: ['admin', 'triage'] })
    },
  })
}

// ---- notifications ----

export function useMarkNotificationsRead() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: () => api.post<{ unread: number }>('/notifications/read'),
    onSuccess: () =>
      qc.setQueryData<InfiniteData<NotificationPage>>(['notifications'], (data) =>
        data
          ? {
              ...data,
              pages: data.pages.map((page) => ({
                ...page,
                unread: 0,
                notifications: page.notifications.map((n) => ({ ...n, read: true })),
              })),
            }
          : data,
      ),
  })
}

// ---- auth ----

export function useRequestLink() {
  return useMutation({
    mutationFn: (input: { email: string; redirect?: string; lang?: Lang }) =>
      api.post<{ ok: boolean }>('/auth/magic-link', input),
  })
}

export function useUpdateMe() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: (input: { name?: string; notify?: boolean; lang?: Lang }) => api.patch<Me>('/me', input),
    onSuccess: (me) => {
      qc.setQueryData(['me'], me)
      qc.invalidateQueries({ queryKey: ['activity'] })
      qc.invalidateQueries({ queryKey: ['posts'] })
    },
  })
}

export function useLogout() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: () => api.post<{ ok: boolean }>('/auth/logout'),
    onSuccess: () => qc.clear(), // drop everything personalised (voted flags, etc.)
  })
}

export function useLogoutAll() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: () => api.post<{ ok: boolean }>('/auth/logout-all'),
    onSuccess: () => qc.clear(),
  })
}

// ---- admin ----

export const adminSettingsQuery = queryOptions({
  queryKey: ['admin', 'settings'],
  queryFn: () => api.get<AdminSettings>('/admin/settings'),
})

export function useUpdateAdminSettings() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: (input: Partial<AdminSettings> & { webhookSecret?: string }) =>
      api.put<AdminSettings>('/admin/settings', input),
    onSuccess: (st) => {
      qc.setQueryData(['admin', 'settings'], st)
      qc.invalidateQueries({ queryKey: ['me'] })
    },
    onError: (error) => {
      // Only a 409 means the form's version is stale; fetch the new one then.
      if (error instanceof ApiError && error.status === 409) {
        void qc.invalidateQueries({ queryKey: ['admin', 'settings'] })
      }
    },
  })
}

export const deliveriesQuery = queryOptions({
  queryKey: ['admin', 'deliveries'],
  queryFn: () => api.get<Deliveries>('/admin/deliveries'),
})

export function useRetryMail() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: () => api.post<{ retried: number }>('/admin/deliveries/retry-mail'),
    onSuccess: () => qc.invalidateQueries({ queryKey: ['admin', 'deliveries'] }),
  })
}

export function useSendDigestPreview() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: () => api.post<{ ok: boolean }>('/admin/digest/preview'),
    onSuccess: () => qc.invalidateQueries({ queryKey: ['admin', 'deliveries'] }),
  })
}

/** Sign in with the 6-digit code from the email; returns where to go next. */
export function useVerifyCode() {
  return useMutation({
    mutationFn: (input: { email: string; code: string; redirect: string }) =>
      api.post<{ redirect: string }>('/auth/verify-code', input),
  })
}

export function useSetLogo() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: (file: File | null) =>
      file ? api.upload<AdminSettings>('/admin/logo', file) : api.del<AdminSettings>('/admin/logo'),
    onSuccess: (st) => {
      qc.setQueryData(['admin', 'settings'], st)
      qc.invalidateQueries({ queryKey: ['me'] })
    },
  })
}

export const apiTokensQuery = queryOptions({
  queryKey: ['admin', 'api-tokens'],
  queryFn: () => api.get<{ tokens: ApiToken[] }>('/admin/api-tokens'),
})

export function useCreateApiToken() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: (input: { name: string; scope: 'read' | 'write' }) =>
      api.post<CreatedApiToken>('/admin/api-tokens', input),
    onSuccess: () => qc.invalidateQueries({ queryKey: ['admin', 'api-tokens'] }),
  })
}

export function useRevokeApiToken() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: (id: number) => api.del<void>(`/admin/api-tokens/${id}`),
    onSuccess: () => qc.invalidateQueries({ queryKey: ['admin', 'api-tokens'] }),
  })
}

export function useTestWebhook() {
  return useMutation({
    mutationFn: () => api.post<{ ok: boolean }>('/admin/webhook/test'),
  })
}

export function useCreateCategory() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: (name: string) => api.post<Category>('/admin/categories', { name }),
    onSuccess: () => qc.invalidateQueries({ queryKey: ['me'] }),
  })
}

export function useUpdateCategory() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: ({ id, name, position }: { id: number; name: string; position?: number }) =>
      api.patch<Category>(`/admin/categories/${id}`, { name, position }),
    onSuccess: () => {
      qc.invalidateQueries({ queryKey: ['me'] })
      qc.invalidateQueries({ queryKey: ['posts'] })
    },
  })
}

export function useDeleteCategory() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: (id: number) => api.del<void>(`/admin/categories/${id}`),
    onSuccess: () => {
      qc.invalidateQueries({ queryKey: ['me'] })
      qc.invalidateQueries({ queryKey: ['posts'] })
    },
  })
}

function refreshStatuses(qc: QueryClient) {
  for (const queryKey of [
    ['me'],
    ['posts'],
    ['post'],
    ['roadmap'],
    ['changelog'],
    ['activity'],
    ['admin', 'triage'],
    ['notifications'],
  ]) {
    qc.invalidateQueries({ queryKey })
  }
}

export function usePreviewImport() {
  return useMutation({
    mutationFn: (input: { ideas: string; comments: string }) =>
      api.post<ImportReport>('/admin/import/preview', input),
  })
}

export function useRunImport() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: (input: { ideas: string; comments: string }) =>
      api.post<ImportReport>('/admin/import', input),
    onSuccess: () => refreshStatuses(qc),
  })
}

export function useCreateStatus() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: (input: { name: string; kind: StatusKind }) =>
      api.post<StatusDef>('/admin/statuses', input),
    onSuccess: () => refreshStatuses(qc),
  })
}

export function useRenameStatus() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: ({ slug, name }: { slug: string; name: string }) =>
      api.patch<StatusDef>(`/admin/statuses/${slug}`, { name }),
    onSuccess: () => refreshStatuses(qc),
  })
}

export function useDeleteStatus() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: ({ slug, moveTo }: { slug: string; moveTo: string }) =>
      api.del<void>(`/admin/statuses/${slug}`, { moveTo }),
    onSuccess: () => refreshStatuses(qc),
  })
}

export const adminUsersQuery = queryOptions({
  queryKey: ['admin', 'users'],
  queryFn: () => api.get<{ users: AdminUser[] }>('/admin/users').then((r) => r.users),
})

export function useSetUserRole() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: ({ id, isAdmin }: { id: number; isAdmin: boolean }) =>
      api.patch<AdminUser>(`/admin/users/${id}/role`, { isAdmin }),
    onSuccess: () => {
      qc.invalidateQueries({ queryKey: ['admin', 'users'] })
      qc.invalidateQueries({ queryKey: ['me'] })
    },
  })
}

/** Admin: move several ideas to one status; each is notified like a single save. */
export function useBulkSetStatus() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: (body: { ids: number[]; status: string }) =>
      api.post<{ updated: number[]; failed: number[]; notified: number }>('/admin/posts/bulk-status', body),
    onSettled: () => {
      void qc.invalidateQueries({ queryKey: ['admin', 'triage'] })
      void qc.invalidateQueries({ queryKey: ['posts'] })
      void qc.invalidateQueries({ queryKey: ['post'] })
      void qc.invalidateQueries({ queryKey: ['roadmap'] })
    },
  })
}
