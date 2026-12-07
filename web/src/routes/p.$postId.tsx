import { useSuspenseInfiniteQuery, useSuspenseQuery } from '@tanstack/react-query'
import { useEffect, useState, type FormEvent } from 'react'
import { Link, useLocation, useParams } from 'wouter'
import { ApiError } from '../api/client'
import {
  commentsQuery,
  meQuery,
  postQuery,
  useCreateComment,
  useDeleteComment,
  useEditComment,
  useDeletePost,
  useSetChangelogPublished,
  useToggleFollow,
  useUpdatePost,
} from '../api/queries'
import { isClosed, type Attachment, type Category, type Post, type StatusDef } from '../api/types'
import { AdminActions } from '../components/AdminActions'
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
import { useUnsavedChanges } from '../useUnsavedChanges'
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
  const {
    data: commentPages,
    hasNextPage,
    fetchNextPage,
    isFetchingNextPage,
  } = useSuspenseInfiniteQuery(commentsQuery(id))
  const comments = [...commentPages.pages].reverse().flatMap((page) => page.comments)
  useDocumentTitle(post.title)
  // Back goes to the list the reader came from (board or roadmap), not always the board.
  const backLink = getReturnLink()

  const user = me.user
  const categories = me.site?.categories ?? []
  const statuses = me.site?.statuses ?? []
  const isAuthor = Boolean(user && user.id === post.author.id)
  const isOpen = post.statusKind === 'open' || (!post.statusKind && post.status === 'open')
  // Admins tidy any idea (typos, a clearer title); members edit their own while it is open.
  const canEdit = ((isAuthor && isOpen) || Boolean(user?.isAdmin)) && !post.mergedInto
  const canDelete = canEdit || Boolean(user?.isAdmin)
  const closed = isClosed(post.status, post.statusKind) || Boolean(post.mergedInto)

  const [editing, setEditing] = useState(false)
  const [confirmDelete, setConfirmDelete] = useState(false)
  const [commentBody, setCommentBody] = useState('')
  const [commentImages, setCommentImages] = useState<Attachment[]>([])
  const commentUpload = useImageUpload(commentImages, setCommentImages, 2)
  useUnsavedChanges(
    !editing && (commentBody.trim() !== '' || commentImages.length > 0 || commentUpload.uploading > 0),
    t('common.unsavedLeave'),
  )

  const delPost = useDeletePost()
  const createComment = useCreateComment(post.id)
  const delComment = useDeleteComment(post.id)
  const editComment = useEditComment(post.id)
  const follow = useToggleFollow(post.id)

  function submitComment() {
    if (!commentBody.trim() || createComment.isPending || commentUpload.uploading > 0) return
    const body = commentBody
    const imageIDs = commentImages.map((a) => a.id)
    createComment.mutate(
      { body, attachmentIds: imageIDs },
      {
        onSuccess: () => {
          // Keep anything typed or attached while the request was in flight.
          setCommentBody((current) => (current === body ? '' : current))
          setCommentImages((current) =>
            current.length === imageIDs.length && current.every((a) => imageIDs.includes(a.id)) ? [] : current,
          )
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
                <StatusBadge status={post.status} name={post.statusName} kind={post.statusKind} />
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
                    onClick={() => {
                      if (follow.isPending) return
                      follow.mutate(undefined, { onError: (err) => toast.error(err.message) })
                    }}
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
            <div className={s.confirm} role="group" aria-label={t('post.deleteConfirm')}>
              <p className={s.confirmText}>{t('post.deleteConfirm')}</p>
              <Button
                variant="danger"
                size="sm"
                loading={delPost.isPending}
                onClick={() => {
                  if (delPost.isPending) return
                  delPost.mutate(post.id, {
                    onSuccess: () => {
                      toast.info(t('post.deleted'))
                      navigate('/')
                    },
                    onError: (err) => toast.error(err.message),
                  })
                }}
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

      {user?.isAdmin && !post.mergedInto && (
        <AdminBox
          key={`${post.status}:${post.category?.id ?? 0}:${post.response ?? ''}`}
          post={post}
          categories={categories}
          statuses={statuses}
        />
      )}

      <section className={s.comments} aria-label={t('post.commentsAria')}>
        <div className={s.commentsHeader}>
          <h2 className={s.commentsTitle}>
            {post.comments === 0
              ? t('post.discussion')
              : t(post.comments === 1 ? 'comments.one' : 'comments.other', { n: post.comments })}
          </h2>
        </div>

        {comments.length === 0 && (
          <p className={`${s.noComments} muted small`}>{t('post.noComments')}</p>
        )}

        {hasNextPage && (
          <div className={s.loadEarlier}>
            <Button
              type="button"
              variant="secondary"
              size="sm"
              onClick={() => fetchNextPage()}
              disabled={isFetchingNextPage}
            >
              {isFetchingNextPage ? t('common.loading') : t('comments.loadEarlier')}
            </Button>
          </div>
        )}

        {comments.map((c) => (
          <CommentItem
            key={c.id}
            comment={c}
            canDelete={Boolean(user && (user.id === c.author.id || user.isAdmin))}
            isOwn={Boolean(user && user.id === c.author.id)}
            onEdit={(body) => editComment.mutateAsync({ id: c.id, body })}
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
            <form className={s.composer} onSubmit={onComment} onPaste={commentUpload.onPaste}>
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
              <ImagePicker upload={commentUpload} items={commentImages} max={2} compact />
              <div className={s.composerFoot}>
                <span className={s.shortcutHint} aria-hidden="true">
                  <kbd className="kbd">{modKey}</kbd>
                  <kbd className="kbd">↵</kbd>
                  <span>{t('post.sendHint')}</span>
                </span>
                <Button
                  type="submit"
                  loading={createComment.isPending}
                  disabled={!commentBody.trim() || commentUpload.uploading > 0}
                >
                  {t(commentUpload.uploading > 0 ? 'images.uploading' : 'post.commentSubmit')}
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
  const upload = useImageUpload(attachments, setAttachments, 3)
  const update = useUpdatePost(post.id)
  const initialCategoryId = post.category ? String(post.category.id) : ''
  const initialAttachmentIds = (post.attachments ?? []).map((a) => a.id).join(',')
  const dirty =
    upload.uploading > 0 ||
    title !== post.title ||
    body !== (post.body ?? '') ||
    categoryId !== initialCategoryId ||
    attachments.map((a) => a.id).join(',') !== initialAttachmentIds
  useUnsavedChanges(dirty, t('common.unsavedLeave'))

  // The selected topic may have been deleted since this form opened.
  useEffect(() => {
    if (categoryId && !categories.some((c) => String(c.id) === categoryId)) setCategoryId('')
  }, [categories, categoryId])

  function cancel() {
    if (dirty && typeof window.confirm === 'function' && !window.confirm(t('common.unsavedLeave'))) return
    onDone()
  }

  function onSubmit(e: FormEvent) {
    e.preventDefault()
    if (update.isPending || upload.uploading > 0) return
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
      <ImagePicker upload={upload} items={attachments} max={3} deferDelete />
      {update.error && (
        <p className="error-text" role="alert">
          {update.error.message}
        </p>
      )}
      <div className={s.actions}>
        <Button variant="secondary" onClick={cancel}>
          {t('comment.cancel')}
        </Button>
        <Button
          type="submit"
          loading={update.isPending}
          disabled={title.trim().length < 5 || upload.uploading > 0}
        >
          {t(upload.uploading > 0 ? 'images.uploading' : 'common.save')}
        </Button>
      </div>
    </form>
  )
}

function AdminBox({ post, categories, statuses }: { post: Post; categories: Category[]; statuses: StatusDef[] }) {
  const t = useT()
  const [dirty, setDirty] = useState(false)
  return (
    <details
      className={s.admin}
      onToggle={(e) => {
        if (e.currentTarget.open || !dirty) return
        if (typeof window.confirm === 'function' && !window.confirm(t('common.unsavedLeave'))) {
          e.currentTarget.open = true
        }
      }}
    >
      <summary className={s.adminSummary}>
        <span className={s.adminTitle}>
          <SlidersIcon size={14} />
          <span>{t('admin.box')}</span>
        </span>
        <ChevronDownIcon size={15} className={s.chevron} />
      </summary>
      <div className={s.adminForm}>
        <AdminActions key={post.id} post={post} categories={categories} statuses={statuses} onDirtyChange={setDirty} />
        {post.changelogPublishedAt && <ChangelogControl post={post} />}
      </div>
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
        onClick={() => {
          if (setPublished.isPending) return
          setPublished.mutate(!published, {
            onSuccess: (p) =>
              toast.info(t(p.changelogPublishedAt ? 'admin.changelogPublished' : 'admin.changelogUnpublished')),
            onError: (err) => toast.error(err.message),
          })
        }}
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
