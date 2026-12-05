import { useQuery, useSuspenseQuery } from '@tanstack/react-query'
import { useState, type FormEvent } from 'react'
import { Link, useLocation, useParams } from 'wouter'
import { ApiError } from '../api/client'
import {
  commentsQuery,
  meQuery,
  postQuery,
  similarQuery,
  useCreateComment,
  useDeleteComment,
  useDeletePost,
  useMergePost,
  useSetChangelogPublished,
  useSetStatus,
  useToggleFollow,
  useUpdatePost,
} from '../api/queries'
import { isClosed, STATUSES, type Attachment, type Category, type Post, type Status } from '../api/types'
import { Avatar } from '../components/Avatar'
import { Button } from '../components/Button'
import { CommentItem } from '../components/CommentItem'
import { fieldClass, Input, Textarea } from '../components/Field'
import { ArrowLeftIcon, BellIcon, ChevronDownIcon, LockIcon, SlidersIcon, SparkleIcon } from '../components/Icons'
import { ImageGallery } from '../components/ImageGallery'
import { ImagePicker, useImageUpload } from '../components/ImagePicker'
import { Markdown } from '../components/Markdown'
import { StatusBadge } from '../components/StatusBadge'
import { toast } from '../components/Toast'
import { VoteButton } from '../components/VoteButton'
import { formatDate, postParam, timeAgo } from '../components/text'
import { errorText, useT } from '../i18n'
import { buildUrl, getReturnLink, useDocumentTitle } from '../router'
import s from './p.$postId.module.css'

// The composer accepts ⌘↵ and Ctrl↵; show the key the platform actually has.
const modKey = /Mac|iP(hone|ad|od)/.test(navigator.userAgent) ? '⌘' : 'Ctrl'

export function parsePostId(param: string): number {
  const n = Number.parseInt(param, 10)
  if (!Number.isFinite(n) || n <= 0) {
    throw new ApiError(404, 'not_found', errorText('post_not_found'))
  }
  return n
}

export function PostDetail() {
  const t = useT()
  const { postId = '' } = useParams<{ postId: string }>()
  const id = parsePostId(postId)
  const [, navigate] = useLocation()
  const { data: me } = useSuspenseQuery(meQuery)
  const { data: post } = useSuspenseQuery(postQuery(id))
  const { data: comments } = useSuspenseQuery(commentsQuery(id))
  useDocumentTitle(post.title)
  // Back goes to the list the reader came from (board or roadmap), not always the board.
  const backLink = getReturnLink()

  const user = me.user
  const categories = me.site?.categories ?? []
  const isAuthor = Boolean(user && user.id === post.author.id)
  const canEdit = isAuthor && post.status === 'open' && !post.mergedInto
  const canDelete = canEdit || Boolean(user?.isAdmin)
  const closed = isClosed(post.status) || Boolean(post.mergedInto)

  const [editing, setEditing] = useState(false)
  const [confirmDelete, setConfirmDelete] = useState(false)
  const [commentBody, setCommentBody] = useState('')
  const [commentImages, setCommentImages] = useState<Attachment[]>([])
  const { onPaste: onPasteCommentImage } = useImageUpload(commentImages, setCommentImages, 2)

  const delPost = useDeletePost()
  const createComment = useCreateComment(post.id)
  const delComment = useDeleteComment(post.id)
  const follow = useToggleFollow(post.id)

  function submitComment() {
    if (!commentBody.trim() || createComment.isPending) return
    createComment.mutate(
      { body: commentBody, attachmentIds: commentImages.map((a) => a.id) },
      {
        onSuccess: () => {
          setCommentBody('')
          setCommentImages([])
        },
        onError: (err) => toast.error(err.message),
      },
    )
  }

  function onComment(e: FormEvent) {
    e.preventDefault()
    submitComment()
  }

  return (
    <div>
      <Link href={backLink.href} className="back">
        <ArrowLeftIcon size={15} />
        <span>{backLink.label}</span>
      </Link>

      {editing ? (
        <div className={s.articleCard}>
          <EditForm post={post} categories={categories} onDone={() => setEditing(false)} />
        </div>
      ) : (
        <article className={s.articleCard}>
          <div className={s.top}>
            <VoteButton post={post} />
            <div className={s.heading}>
              <h1>{post.title}</h1>
              <div className={s.meta}>
                <StatusBadge status={post.status} />
                {post.category && <span className={s.category}>{post.category.name}</span>}
                <span className={s.authorWrap}>
                  <Avatar name={post.author.name} size="sm" isAdmin={post.author.isAdmin} />
                  <span>{post.author.name}</span>
                </span>
                <span className={s.dot} aria-hidden="true">
                  ·
                </span>
                <span>{timeAgo(post.createdAt)}</span>
                {user && !post.mergedInto && (
                  <Button
                    variant="ghost"
                    size="sm"
                    loading={follow.isPending}
                    onClick={() => follow.mutate(undefined, { onError: (err) => toast.error(err.message) })}
                  >
                    <BellIcon size={13} />
                    <span>{post.following ? t('follow.following') : t('follow.follow')}</span>
                  </Button>
                )}
                {(canEdit || canDelete) && (
                  <span className={s.metaActions}>
                    {canEdit && (
                      <Button variant="ghost" size="sm" onClick={() => setEditing(true)}>
                        {t('common.edit')}
                      </Button>
                    )}
                    {canDelete && !confirmDelete && (
                      <Button variant="danger" size="sm" onClick={() => setConfirmDelete(true)}>
                        {t('common.delete')}
                      </Button>
                    )}
                  </span>
                )}
              </div>
            </div>
          </div>

          {confirmDelete && (
            <div className={s.confirm}>
              <p className={s.confirmText}>{t('post.deleteConfirm')}</p>
              <Button
                variant="danger"
                size="sm"
                loading={delPost.isPending}
                onClick={() =>
                  delPost.mutate(post.id, {
                    onSuccess: () => {
                      toast.info(t('post.deleted'))
                      navigate('/')
                    },
                    onError: (err) => toast.error(err.message),
                  })
                }
              >
                {t('comment.yesDelete')}
              </Button>
              <Button variant="ghost" size="sm" autoFocus onClick={() => setConfirmDelete(false)}>
                {t('comment.cancel')}
              </Button>
            </div>
          )}

          {post.mergedInto && (
            <aside className={s.mergedBanner} role="status">
              <span>{t('post.mergedIntoPrefix')} </span>
              <Link href={`/p/${postParam(post.mergedInto)}`}>{post.mergedInto.title}</Link>
            </aside>
          )}

          {post.body && (
            <div className={`${s.body} prose`}>
              <Markdown text={post.body} />
            </div>
          )}

          <ImageGallery attachments={post.attachments} />

          {post.response && (
            <aside className={s.response} aria-label={t('post.officialResponse')}>
              <p className={s.responseHead}>
                <SparkleIcon size={14} className={s.responseIcon} />
                <span>
                  {t('post.officialResponse')} —{' '}
                  {post.responseBy || t('post.team', { site: me.siteName })}
                </span>
              </p>
              <div className="prose">
                <Markdown text={post.response} />
              </div>
            </aside>
          )}
        </article>
      )}

      {user?.isAdmin && (
        <AdminBox
          key={`${post.status}:${post.category?.id ?? 0}:${post.response ?? ''}`}
          post={post}
          categories={categories}
        />
      )}

      <section className={s.comments} aria-label={t('post.commentsAria')}>
        <div className={s.commentsHeader}>
          <h2 className={s.commentsTitle}>
            {comments.length === 0
              ? t('post.discussion')
              : t(comments.length === 1 ? 'comments.one' : 'comments.other', { n: comments.length })}
          </h2>
        </div>

        {comments.length === 0 && (
          <p className={`${s.noComments} muted small`}>{t('post.noComments')}</p>
        )}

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
            <p className={s.closedNote}>
              <LockIcon size={14} />
              <span>{t('post.closedNote')}</span>
            </p>
          ) : !user ? (
            <p className="muted small">
              <Link
                href={buildUrl('/signin', { redirect: `/p/${postParam(post)}`, intent: 'comment' })}
              >
                {t('post.signInPrefix')}
              </Link>
              {t('post.signInSuffix')}
            </p>
          ) : (
            <form className={s.composer} onSubmit={onComment} onPaste={onPasteCommentImage}>
              <Textarea
                label={<span className="visually-hidden">{t('post.commentLabel')}</span>}
                placeholder={t('post.commentPlaceholder')}
                value={commentBody}
                onChange={(e) => setCommentBody(e.target.value)}
                onKeyDown={(e) => {
                  if ((e.metaKey || e.ctrlKey) && e.key === 'Enter') {
                    e.preventDefault()
                    submitComment()
                  }
                }}
                maxLength={2000}
                counter
                style={{ minHeight: 96 }}
              />
              <ImagePicker items={commentImages} onChange={setCommentImages} max={2} compact />
              <div className={s.composerFoot}>
                <span className={s.shortcutHint} aria-hidden="true">
                  <kbd className="kbd">{modKey}</kbd>
                  <kbd className="kbd">↵</kbd>
                  <span>{t('post.sendHint')}</span>
                </span>
                <Button type="submit" loading={createComment.isPending} disabled={!commentBody.trim()}>
                  {t('post.commentSubmit')}
                </Button>
              </div>
            </form>
          )}
        </div>
      </section>
    </div>
  )
}

function EditForm({
  post,
  categories,
  onDone,
}: {
  post: Post
  categories: Category[]
  onDone: () => void
}) {
  const t = useT()
  const [title, setTitle] = useState(post.title)
  const [body, setBody] = useState(post.body ?? '')
  const [categoryId, setCategoryId] = useState(post.category ? String(post.category.id) : '')
  const [attachments, setAttachments] = useState<Attachment[]>(post.attachments ?? [])
  const update = useUpdatePost(post.id)

  function onSubmit(e: FormEvent) {
    e.preventDefault()
    update.mutate(
      {
        title,
        body,
        categoryId: categoryId ? Number(categoryId) : null,
        attachmentIds: attachments.map((a) => a.id),
      },
      {
        onSuccess: () => {
          toast.info(t('post.saved'))
          onDone()
        },
      },
    )
  }

  return (
    <form className="stack" onSubmit={onSubmit}>
      <Input
        label={t('new.titleLabel')}
        value={title}
        onChange={(e) => setTitle(e.target.value)}
        minLength={5}
        maxLength={120}
        counter
        required
        autoFocus
        hint={title.trim() && title.trim().length < 5 ? t('new.titleMin') : undefined}
      />
      {categories.length > 0 && (
        <div>
          <label className="small muted" htmlFor="edit-category" style={{ display: 'block', marginBottom: 6 }}>
            {t('new.categoryLabel')}
          </label>
          <select
            id="edit-category"
            className={fieldClass}
            value={categoryId}
            onChange={(e) => setCategoryId(e.target.value)}
          >
            <option value="">{t('new.categoryNone')}</option>
            {categories.map((c) => (
              <option key={c.id} value={String(c.id)}>
                {c.name}
              </option>
            ))}
          </select>
        </div>
      )}
      <Textarea
        label={t('post.detailsLabel')}
        hint={t('new.bodyHint')}
        value={body}
        onChange={(e) => setBody(e.target.value)}
        maxLength={5000}
        counter
      />
      <ImagePicker items={attachments} onChange={setAttachments} max={3} deferDelete />
      {update.error && <p className="error-text">{update.error.message}</p>}
      <div className={s.actions}>
        <Button variant="secondary" onClick={onDone}>
          {t('comment.cancel')}
        </Button>
        <Button type="submit" loading={update.isPending} disabled={title.trim().length < 5}>
          {t('common.save')}
        </Button>
      </div>
    </form>
  )
}

function AdminBox({ post, categories }: { post: Post; categories: Category[] }) {
  const t = useT()
  const [status, setStatus] = useState<Status>(post.status)
  const [categoryId, setCategoryId] = useState(post.category ? String(post.category.id) : '')
  const [response, setResponse] = useState(post.response ?? '')
  const [mergeQuery, setMergeQuery] = useState('')
  const [confirmMerge, setConfirmMerge] = useState<{ id: number; title: string } | null>(null)
  const save = useSetStatus(post.id)
  const merge = useMergePost(post.id)
  const { data: candidates = [] } = useQuery(similarQuery(mergeQuery))
  const mergeCandidates = candidates.filter((c) => c.id !== post.id)

  function onSubmit(e: FormEvent) {
    e.preventDefault()
    save.mutate(
      { status, response, categoryId: categoryId ? Number(categoryId) : null },
      {
        onSuccess: (res) => {
          if (res.failed > 0) toast.error(t('admin.updatedEmailFailed', { n: res.failed }))
          else toast.info(t('admin.updated'))
        },
        onError: (err) => toast.error(err.message),
      },
    )
  }

  return (
    <details className={s.admin}>
      <summary className={s.adminSummary}>
        <span className={s.adminTitle}>
          <SlidersIcon size={14} />
          <span>{t('admin.box')}</span>
        </span>
        <ChevronDownIcon size={15} className={s.chevron} />
      </summary>
      <form className={`stack ${s.adminForm}`} onSubmit={onSubmit}>
        <div>
          <label className="small muted" htmlFor="admin-status" style={{ display: 'block', marginBottom: 6 }}>
            {t('admin.statusLabel')}
          </label>
          <select
            id="admin-status"
            className={fieldClass}
            value={status}
            onChange={(e) => setStatus(e.target.value as Status)}
          >
            {STATUSES.map((st) => (
              <option key={st} value={st}>
                {t(`status.${st}`)}
              </option>
            ))}
          </select>
        </div>
        {categories.length > 0 && (
          <div>
            <label className="small muted" htmlFor="admin-category" style={{ display: 'block', marginBottom: 6 }}>
              {t('new.categoryLabel')}
            </label>
            <select
              id="admin-category"
              className={fieldClass}
              value={categoryId}
              onChange={(e) => setCategoryId(e.target.value)}
            >
              <option value="">{t('new.categoryNone')}</option>
              {categories.map((c) => (
                <option key={c.id} value={String(c.id)}>
                  {c.name}
                </option>
              ))}
            </select>
          </div>
        )}
        <Textarea
          label={t('admin.responseLabel')}
          placeholder={t('admin.responsePlaceholder')}
          value={response}
          onChange={(e) => setResponse(e.target.value)}
          maxLength={5000}
          counter
          style={{ minHeight: 88 }}
        />
        <div className={s.actions}>
          <Button type="submit" loading={save.isPending}>
            {t('admin.saveStatus')}
          </Button>
        </div>

        {(post.changelogPublishedAt || (post.status === 'done' && !post.mergedInto)) && (
          <ChangelogControl post={post} />
        )}

        {!post.mergedInto && (
          <div className={s.mergeBox}>
            <Input
              label={t('admin.mergeLabel')}
              placeholder={t('admin.mergePlaceholder')}
              value={mergeQuery}
              onChange={(e) => setMergeQuery(e.target.value)}
            />
            {mergeCandidates.length > 0 && (
              <div className={s.mergeList}>
                {mergeCandidates.map((cand) => (
                  <div key={cand.id} className={s.mergeItem}>
                    <span>{cand.title}</span>
                    <Button
                      type="button"
                      variant="secondary"
                      size="sm"
                      disabled={merge.isPending}
                      onClick={() => setConfirmMerge({ id: cand.id, title: cand.title })}
                    >
                      {t('admin.mergeBtn')}
                    </Button>
                  </div>
                ))}
              </div>
            )}
            {confirmMerge && (
              <div className={s.confirm} role="group" aria-label={t('admin.mergeBtn')}>
                <span className={s.confirmText}>{t('admin.mergeConfirm', { title: confirmMerge.title })}</span>
                <Button
                  type="button"
                  variant="danger"
                  size="sm"
                  loading={merge.isPending}
                  onClick={() =>
                    merge.mutate(confirmMerge.id, {
                      onSuccess: () => {
                        setConfirmMerge(null)
                        setMergeQuery('')
                        toast.info(t('admin.merged'))
                      },
                      onError: (err) => toast.error(err.message),
                    })
                  }
                >
                  {t('admin.yesMerge')}
                </Button>
                <Button type="button" variant="ghost" size="sm" autoFocus onClick={() => setConfirmMerge(null)}>
                  {t('comment.cancel')}
                </Button>
              </div>
            )}
          </div>
        )}
      </form>
    </details>
  )
}

function ChangelogControl({ post }: { post: Post }) {
  const t = useT()
  const setPublished = useSetChangelogPublished(post.id)
  const published = Boolean(post.changelogPublishedAt)

  return (
    <div className={s.changelogBox}>
      <div>
        <p className={s.changelogTitle}>{t('admin.changelogLabel')}</p>
        <p className="muted small">{t('admin.changelogHint')}</p>
      </div>
      <Button
        type="button"
        variant="secondary"
        size="sm"
        loading={setPublished.isPending}
        onClick={() =>
          setPublished.mutate(!published, {
            onSuccess: (p) =>
              toast.info(t(p.changelogPublishedAt ? 'admin.changelogPublished' : 'admin.changelogUnpublished')),
            onError: (err) => toast.error(err.message),
          })
        }
      >
        {published ? t('admin.changelogUnpublish') : t('admin.changelogPublish')}
      </Button>
      {published && post.changelogPublishedAt && (
        <p className="muted small">
          {t('changelog.pageTitle')} · {formatDate(post.changelogPublishedAt)}
        </p>
      )}
    </div>
  )
}
