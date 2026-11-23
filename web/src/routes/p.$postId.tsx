import { useSuspenseQuery } from '@tanstack/react-query'
import { createFileRoute, Link, notFound } from '@tanstack/react-router'
import { useState, type FormEvent } from 'react'
import {
  commentsQuery,
  meQuery,
  postQuery,
  useCreateComment,
  useDeleteComment,
  useDeletePost,
  useSetStatus,
  useUpdatePost,
} from '../api/queries'
import { isClosed, STATUSES, STATUS_LABEL, type Post, type Status } from '../api/types'
import { Button } from '../components/Button'
import { CommentItem } from '../components/CommentItem'
import { fieldClass, Input, Textarea } from '../components/Field'
import { StatusBadge } from '../components/StatusBadge'
import { toast } from '../components/Toast'
import { VoteButton } from '../components/VoteButton'
import { Linkify, postParam, timeAgo } from '../components/text'
import s from './p.$postId.module.css'

export function parsePostId(param: string): number {
  const n = Number.parseInt(param, 10)
  if (!Number.isFinite(n) || n <= 0) throw notFound()
  return n
}

export const Route = createFileRoute('/p/$postId')({
  loader: async ({ context, params }) => {
    const id = parsePostId(params.postId)
    await Promise.all([
      context.queryClient.ensureQueryData(postQuery(id)),
      context.queryClient.ensureQueryData(commentsQuery(id)),
    ])
    return { id }
  },
  component: PostDetail,
})

function PostDetail() {
  const { id } = Route.useLoaderData()
  const navigate = Route.useNavigate()
  const { data: me } = useSuspenseQuery(meQuery)
  const { data: post } = useSuspenseQuery(postQuery(id))
  const { data: comments } = useSuspenseQuery(commentsQuery(id))

  const user = me.user
  const isAuthor = Boolean(user && user.id === post.author.id)
  const canEdit = isAuthor && post.status === 'open'
  const canDelete = canEdit || Boolean(user?.isAdmin)
  const closed = isClosed(post.status)

  const [editing, setEditing] = useState(false)
  const [confirmDelete, setConfirmDelete] = useState(false)
  const [commentBody, setCommentBody] = useState('')

  const delPost = useDeletePost()
  const createComment = useCreateComment(post.id)
  const delComment = useDeleteComment(post.id)

  function onComment(e: FormEvent) {
    e.preventDefault()
    if (!commentBody.trim()) return
    createComment.mutate(commentBody, {
      onSuccess: () => setCommentBody(''),
      onError: (err) => toast.error(err.message),
    })
  }

  return (
    <div>
      <Link to="/" className="back">
        ← All ideas
      </Link>

      {editing ? (
        <EditForm post={post} onDone={() => setEditing(false)} />
      ) : (
        <article>
          <div className={s.top}>
            <VoteButton post={post} />
            <div className={s.heading}>
              <h1>{post.title}</h1>
              <div className={s.meta}>
                <StatusBadge status={post.status} />
                <span className={s.dot} aria-hidden="true">
                  ·
                </span>
                <span>by {post.author.name}</span>
                <span className={s.dot} aria-hidden="true">
                  ·
                </span>
                <span>{timeAgo(post.createdAt)}</span>
                {(canEdit || canDelete) && (
                  <span className={s.metaActions}>
                    {canEdit && (
                      <Button variant="ghost" size="sm" onClick={() => setEditing(true)}>
                        Edit
                      </Button>
                    )}
                    {canDelete && !confirmDelete && (
                      <Button variant="danger" size="sm" onClick={() => setConfirmDelete(true)}>
                        Delete
                      </Button>
                    )}
                  </span>
                )}
              </div>
            </div>
          </div>

          {confirmDelete && (
            <div className={s.confirm}>
              <p className={s.confirmText}>
                Delete this idea? Comments and votes will go with it.
              </p>
              <Button
                variant="danger"
                size="sm"
                loading={delPost.isPending}
                onClick={() =>
                  delPost.mutate(post.id, {
                    onSuccess: () => {
                      toast.info('Idea deleted.')
                      navigate({ to: '/' })
                    },
                    onError: (err) => toast.error(err.message),
                  })
                }
              >
                Yes, delete
              </Button>
              <Button variant="ghost" size="sm" autoFocus onClick={() => setConfirmDelete(false)}>
                Cancel
              </Button>
            </div>
          )}

          {post.body && (
            <p className={`${s.body} prose prewrap`}>
              <Linkify text={post.body} />
            </p>
          )}

          {post.response && (
            <aside className={s.response} aria-label="Official response">
              <p className={s.responseHead}>Official response — {post.responseBy || `${me.siteName} team`}</p>
              <p className="prose prewrap">
                <Linkify text={post.response} />
              </p>
            </aside>
          )}
        </article>
      )}

      {user?.isAdmin && <AdminBox key={`${post.status}:${post.response ?? ''}`} post={post} />}

      <section className={s.comments} aria-label="Comments">
        <h2 className={s.commentsTitle}>
          {comments.length === 0 ? 'Comments' : comments.length === 1 ? '1 comment' : `${comments.length} comments`}
        </h2>

        {comments.map((c) => (
          <CommentItem
            key={c.id}
            comment={c}
            canDelete={Boolean(user && (user.id === c.author.id || user.isAdmin))}
            onDelete={() =>
              delComment.mutate(c.id, {
                onError: (err) => toast.error(err.message),
              })
            }
          />
        ))}

        <div className={s.commentForm}>
          {closed && !user?.isAdmin ? (
            <p className="muted small">This idea is closed, so new comments are turned off.</p>
          ) : !user ? (
            <p className="muted small">
              <Link to="/signin" search={{ redirect: `/p/${postParam(post)}` }}>
                Sign in
              </Link>{' '}
              to leave a comment.
            </p>
          ) : (
            <form className="stack" onSubmit={onComment}>
              <Textarea
                label={<span className="visually-hidden">Your comment</span>}
                placeholder="Write a comment…"
                value={commentBody}
                onChange={(e) => setCommentBody(e.target.value)}
                maxLength={2000}
                counter
                style={{ minHeight: 96 }}
              />
              <div className={s.actions}>
                <Button type="submit" loading={createComment.isPending} disabled={!commentBody.trim()}>
                  Send
                </Button>
              </div>
            </form>
          )}
        </div>
      </section>
    </div>
  )
}

function EditForm({ post, onDone }: { post: Post; onDone: () => void }) {
  const [title, setTitle] = useState(post.title)
  const [body, setBody] = useState(post.body ?? '')
  const update = useUpdatePost(post.id)

  function onSubmit(e: FormEvent) {
    e.preventDefault()
    update.mutate(
      { title, body },
      {
        onSuccess: () => {
          toast.info('Saved.')
          onDone()
        },
      },
    )
  }

  return (
    <form className="stack" onSubmit={onSubmit}>
      <Input
        label="Title"
        value={title}
        onChange={(e) => setTitle(e.target.value)}
        minLength={5}
        maxLength={120}
        counter
        required
        autoFocus
      />
      <Textarea label="Details" value={body} onChange={(e) => setBody(e.target.value)} maxLength={5000} counter />
      {update.error && <p className="error-text">{update.error.message}</p>}
      <div className={s.actions}>
        <Button variant="secondary" onClick={onDone}>
          Cancel
        </Button>
        <Button type="submit" loading={update.isPending} disabled={title.trim().length < 5}>
          Save
        </Button>
      </div>
    </form>
  )
}

function AdminBox({ post }: { post: Post }) {
  const [status, setStatus] = useState<Status>(post.status)
  const [response, setResponse] = useState(post.response ?? '')
  const save = useSetStatus(post.id)

  function onSubmit(e: FormEvent) {
    e.preventDefault()
    save.mutate(
      { status, response },
      {
        onSuccess: () => toast.info('Status updated.'),
        onError: (err) => toast.error(err.message),
      },
    )
  }

  return (
    <details className={s.admin}>
      <summary>Team controls — status &amp; official response</summary>
      <form className={`stack ${s.adminForm}`} onSubmit={onSubmit}>
        <div>
          <label className="small muted" htmlFor="admin-status" style={{ display: 'block', marginBottom: 6 }}>
            Status (changing this emails the author and voters)
          </label>
          <select
            id="admin-status"
            className={fieldClass}
            value={status}
            onChange={(e) => setStatus(e.target.value as Status)}
          >
            {STATUSES.map((st) => (
              <option key={st} value={st}>
                {STATUS_LABEL[st]}
              </option>
            ))}
          </select>
        </div>
        <Textarea
          label="Official response (optional)"
          placeholder="Share context with everyone following this idea…"
          value={response}
          onChange={(e) => setResponse(e.target.value)}
          maxLength={5000}
          counter
          style={{ minHeight: 88 }}
        />
        <div className={s.actions}>
          <Button type="submit" loading={save.isPending}>
            Save status
          </Button>
        </div>
      </form>
    </details>
  )
}
