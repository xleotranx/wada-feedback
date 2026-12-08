import { useInfiniteQuery, useQuery, useSuspenseQuery } from '@tanstack/react-query'
import { useEffect, useMemo, useRef, useState, type FormEvent } from 'react'
import { Link, useLocation } from 'wouter'
import { meQuery, postsQuery, similarQuery, useCreatePost } from '../api/queries'
import { DEFAULT_STATUSES, isStatus, isStatusKind, type Attachment, type BoardSearch, type Category } from '../api/types'
import { Button, buttonClass } from '../components/Button'
import { EmptyState } from '../components/EmptyState'
import { fieldClass, Textarea } from '../components/Field'
import { ChevronDownIcon, PlusIcon, SearchIcon, SparkleIcon, XIcon } from '../components/Icons'
import { ImagePicker, useImageUpload } from '../components/ImagePicker'
import { PostRow } from '../components/PostRow'
import { openSignInModal } from '../components/SignInModal'
import { StatusBadge } from '../components/StatusBadge'
import { postParam } from '../components/text'
import { toast } from '../components/Toast'
import { VoteButton } from '../components/VoteButton'
import { clearDraft, DRAFT_KEY, saveDraft } from '../draft'
import { useT } from '../i18n'
import { buildUrl, useDocumentTitle, useSearchParams } from '../router'
import s from './index.module.css'

export function validateBoardSearch(raw: Record<string, unknown>): BoardSearch {
  const out: BoardSearch = {}
  if (raw.sort === 'new' || raw.sort === 'top' || raw.sort === 'trending') out.sort = raw.sort
  if (raw.mine === '1') out.mine = '1'
  if (isStatus(raw.status)) out.status = raw.status.trim()
  if (isStatusKind(raw.statusKind)) out.statusKind = raw.statusKind
  if (typeof raw.category === 'string' && raw.category.trim()) out.category = raw.category.trim()
  if (typeof raw.q === 'string' && raw.q.trim()) out.q = raw.q.trim()
  return out
}

function QuickIdeaComposer({ categories, signedIn }: { categories: Category[]; signedIn: boolean }) {
  const t = useT()
  const [, navigate] = useLocation()
  const create = useCreatePost()
  const [expanded, setExpanded] = useState(false)
  const [confirmDiscard, setConfirmDiscard] = useState(false)
  const [title, setTitle] = useState('')
  const [body, setBody] = useState('')
  const [categoryId, setCategoryId] = useState('')
  const [attachments, setAttachments] = useState<Attachment[]>([])
  const [debounced, setDebounced] = useState('')
  const imageUpload = useImageUpload(attachments, setAttachments, 3)

  useEffect(() => {
    const id = setTimeout(() => setDebounced(title.trim()), 250)
    return () => clearTimeout(id)
  }, [title])
  useEffect(() => {
    if (categoryId && !categories.some((c) => String(c.id) === categoryId)) setCategoryId('')
  }, [categories, categoryId])

  const { data: similar = [] } = useQuery(similarQuery(debounced))
  const dirty = Boolean(title.trim() || body.trim() || categoryId || attachments.length > 0)

  function resetComposer() {
    setTitle(''); setBody(''); setCategoryId(''); setAttachments([]); setConfirmDiscard(false); setExpanded(false)
  }

  function submitIdea() {
    if (create.isPending || imageUpload.uploading > 0 || title.trim().length < 5) return
    create.mutate(
      { title, body, categoryId: categoryId ? Number(categoryId) : null, attachmentIds: attachments.map((a) => a.id) },
      {
        onSuccess: (p) => {
          clearDraft(DRAFT_KEY)
          resetComposer()
          toast.info(t('post.saved'))
          navigate(`/p/${postParam(p)}`)
        },
        onError: (err) => toast.error(err.message),
      },
    )
  }

  function onSubmit(e: FormEvent) {
    e.preventDefault()
    if (title.trim().length < 5) return
    if (!signedIn) {
      saveDraft(DRAFT_KEY, { title, body, categoryId })
      const opened = openSignInModal({
        intent: 'idea',
        redirect: '/new?resume=1&autosubmit=1',
        onSignedIn: submitIdea,
      })
      if (!opened) navigate(buildUrl('/signin', { redirect: '/new?resume=1&autosubmit=1', intent: 'idea' }))
      return
    }
    submitIdea()
  }

  return (
    <form className={s.quickCard} onSubmit={onSubmit} onPaste={signedIn ? imageUpload.onPaste : undefined}>
      <div className={s.quickHead}>
        <label className="visually-hidden" htmlFor="quick-idea-title">{t('new.titleLabel')}</label>
        <input id="quick-idea-title" className={s.quickInput} placeholder={t('board.quickPlaceholder')}
          value={title} onFocus={() => setExpanded(true)}
          onChange={(e) => { setTitle(e.target.value); setConfirmDiscard(false); if (!expanded) setExpanded(true) }}
          maxLength={120} />
        {!expanded && (
          <Button type="button" onClick={() => setExpanded(true)}>
            <PlusIcon size={15} /><span>{t('board.shareIdea')}</span>
          </Button>
        )}
      </div>
      {expanded && (
        <div className={s.quickBody}>
          {title.trim().length > 0 && title.trim().length < 5 && (
            <p className="muted small">{t('new.titleMin')}</p>
          )}
          {similar.length > 0 && (
            <aside className={s.quickSimilar} aria-label={t('new.similarAria')}>
              <p className={s.quickSimilarHead}><SparkleIcon size={13} className={s.quickSimilarIcon} /><span>{t('board.quickSimilar')}</span></p>
              <ul className={s.quickSimilarList}>
                {similar.slice(0, 4).map((p) => (
                  <li key={p.id} className={s.quickSimilarItem}>
                    <div className={s.quickSimilarMain}>
                      <VoteButton post={p} size="sm" showLabel={false} />
                      <Link href={`/p/${postParam(p)}`} className={s.quickSimilarLink}>{p.title}</Link>
                    </div>
                    <StatusBadge status={p.status} name={p.statusName} kind={p.statusKind} />
                  </li>
                ))}
              </ul>
            </aside>
          )}
          <Textarea label={<span className="visually-hidden">{t('new.bodyLabel')}</span>} placeholder={t('new.bodyPlaceholder')}
            value={body} onChange={(e) => { setBody(e.target.value); setConfirmDiscard(false) }} maxLength={5000} style={{ minHeight: 72 }} />
          {signedIn && <ImagePicker upload={imageUpload} items={attachments} max={3} compact />}
          <div className={s.quickRow}>
            {categories.length > 0 && (
              <select className={fieldClass} aria-label={t('new.categoryLabel')} value={categoryId}
                onChange={(e) => { setCategoryId(e.target.value); setConfirmDiscard(false) }} style={{ width: 'auto', minHeight: 34 }}>
                <option value="">{t('new.categoryNone')}</option>
                {categories.map((c) => <option key={c.id} value={String(c.id)}>{c.name}</option>)}
              </select>
            )}
            <div className={s.quickActions}>
              {confirmDiscard ? (
                <>
                  <span className="small muted">{t('post.discardConfirm')}</span>
                  <Button type="button" variant="danger" size="sm" onClick={resetComposer}>{t('post.discardYes')}</Button>
                  <Button type="button" variant="ghost" size="sm" onClick={() => setConfirmDiscard(false)}>{t('post.keepEditing')}</Button>
                </>
              ) : (
                <>
                  <Button type="button" variant="ghost" size="sm" onClick={() => (dirty ? setConfirmDiscard(true) : resetComposer())}>{t('common.cancel')}</Button>
                  <Button type="submit" size="sm" loading={create.isPending} disabled={title.trim().length < 5 || imageUpload.uploading > 0}>
                    {t(imageUpload.uploading > 0 ? 'images.uploading' : 'new.submit')}
                  </Button>
                </>
              )}
            </div>
          </div>
          {create.error && <p className="error-text small" role="alert">{create.error.message}</p>}
        </div>
      )}
    </form>
  )
}

export function Board() {
  const t = useT()
  const rawSearch = useSearchParams()
  const search = useMemo(() => validateBoardSearch(rawSearch), [rawSearch])
  const sort = search.sort ?? 'top'
  const [, navigate] = useLocation()
  const { data: me } = useSuspenseQuery(meQuery)
  const categories = me?.site?.categories ?? []
  const statuses = me?.site?.statuses?.length ? me.site.statuses : DEFAULT_STATUSES
  const knownStatus = !search.status || statuses.some((st) => st.slug === search.status)
  const querySearch = knownStatus ? search : { ...search, status: undefined }
  const { data, isPending, isError, refetch, hasNextPage, isFetchingNextPage, isFetchNextPageError, fetchNextPage } = useInfiniteQuery({ ...postsQuery(querySearch), placeholderData: (prev) => prev })
  const posts = data?.pages.flatMap((p) => p.posts) ?? []

  const searchRef = useRef<HTMLInputElement>(null)
  const [q, setQ] = useState(search.q ?? '')
  useEffect(() => setQ(search.q ?? ''), [search.q])
  useEffect(() => {
    const trimmed = q.trim() || undefined
    if (trimmed === search.q) return
    const timer = setTimeout(() => navigate(buildUrl('/', { ...search, q: trimmed }), { replace: true }), 250)
    return () => clearTimeout(timer)
  }, [q, search, navigate])
  useEffect(() => {
    if (me?.site && search.category && !categories.some((c) => c.slug === search.category)) navigate(buildUrl('/', { ...search, category: undefined }), { replace: true })
  }, [me?.site, categories, search, navigate])
  useEffect(() => {
    if (me?.site && search.status && !knownStatus) navigate(buildUrl('/', { ...search, status: undefined }), { replace: true })
  }, [me?.site, search, knownStatus, navigate])
  useEffect(() => {
    const onKeyDown = (e: KeyboardEvent) => {
      if (e.key !== '/' || e.metaKey || e.ctrlKey || e.altKey) return
      const tg = e.target as HTMLElement | null
      if (tg && (tg.tagName === 'INPUT' || tg.tagName === 'TEXTAREA' || tg.tagName === 'SELECT' || tg.isContentEditable)) return
      if (document.querySelector('[role="dialog"][aria-modal="true"]')) return
      e.preventDefault(); searchRef.current?.focus()
    }
    window.addEventListener('keydown', onKeyDown)
    return () => window.removeEventListener('keydown', onKeyDown)
  }, [])

  const kindFilter = search.statusKind
  const filtered = Boolean(search.status || kindFilter || search.category || search.q || search.mine)
  const onlyMine = Boolean(search.mine) && !search.status && !kindFilter && !search.category && !search.q
  const activeCategory = categories.some((c) => c.slug === search.category) ? (search.category ?? '') : ''
  const visibleStatuses = statuses.filter((st) => st.kind !== 'declined' || search.status === st.slug || kindFilter === 'declined')
  useDocumentTitle(t('board.pageTitle'))

  const boardHref = (over: Partial<BoardSearch>) => buildUrl('/', { mine: search.mine, sort: search.sort, status: search.status, statusKind: kindFilter, category: search.category, q: search.q, ...over })

  return (
    <div>
      <section className={s.hero}>
        <div className={s.heroCopy}>
          <h1>{me?.site?.heroTitle?.trim() || t('board.heroTitle')}</h1>
          <p className="lead">{me?.site?.heroLead?.trim() || t('board.heroLead')}</p>
        </div>
      </section>
      <QuickIdeaComposer categories={categories} signedIn={Boolean(me?.user)} />
      {search.mine && me?.user && (
        <div className={s.mineBanner} role="status">
          <span>{t('board.mineBanner')}</span>
          <Link href="/">{t('board.showAll')}</Link>
        </div>
      )}
      <h2 className="visually-hidden">{t('common.allIdeas')}</h2>
      <div className={s.toolbar}>
        <div className={s.toolbarTop}>
          <div className={s.toolbarControls}>
            <div className={s.segmented} role="group" aria-label={t('board.sortGroup')}>
              {([['top', undefined, 'board.top'], ['new', 'new', 'board.new']] as const).map(([key, param, label]) => (
                <Link key={key} href={boardHref({ sort: param })} className={sort === key ? `${s.segment} ${s.segmentActive}` : s.segment}
                  aria-current={sort === key ? 'true' : undefined}>{t(label)}</Link>
              ))}
            </div>
            {categories.length > 0 && (
              <div className={s.topicFilter}>
                <select id="board-topic" className={activeCategory ? `${s.topicSelect} ${s.topicSelectActive}` : s.topicSelect}
                  aria-label={t('board.filterCategory')} value={activeCategory} onChange={(e) => navigate(boardHref({ category: e.target.value || undefined }))}>
                  <option value="">{t('board.allCategories')}</option>
                  {categories.map((cat) => <option key={cat.id} value={cat.slug}>{cat.name}</option>)}
                </select>
                <ChevronDownIcon size={13} className={s.topicChevron} />
              </div>
            )}
          </div>
          <div className={s.searchWrap}>
            <SearchIcon size={15} className={s.searchIcon} />
            <label className="visually-hidden" htmlFor="board-search">{t('board.searchLabel')}</label>
            <input ref={searchRef} id="board-search" type="search" className={s.search} placeholder={t('board.searchPlaceholder')}
              value={q} onChange={(e) => setQ(e.target.value)}
              onKeyDown={(e) => { if (e.key === 'Escape') { if (q) setQ(''); else searchRef.current?.blur() } }} />
            {q ? (
              <button type="button" className={s.clearBtn} onClick={() => { setQ(''); searchRef.current?.focus() }} aria-label={t('board.clearSearch')}><XIcon size={13} /></button>
            ) : <kbd className={`kbd ${s.searchKbd}`} aria-hidden="true">/</kbd>}
          </div>
        </div>
        <div className={s.statusBar}>
          <nav className={s.chipRow} aria-label={t('board.filterStatus')}>
            <Link href={boardHref({ status: undefined, statusKind: undefined })} className={!search.status && !kindFilter ? `${s.chip} ${s.chipActive}` : s.chip}
              aria-current={!search.status && !kindFilter ? 'true' : undefined}>{t('board.all')}</Link>
            {visibleStatuses.map((st) => (
              <Link key={st.slug} href={boardHref({ status: st.slug, statusKind: undefined })}
                className={search.status === st.slug ? `${s.chip} ${s.chipActive}` : s.chip} aria-current={search.status === st.slug ? 'true' : undefined}>
                <span className={`${s.statusDot} ${s[st.kind]}`} aria-hidden="true" />
                <span>{st.name.trim() || t(`status.${st.kind}`)}</span>
              </Link>
            ))}
          </nav>
          {filtered && (
            <div className={s.filterReset}>
              {kindFilter && <span className="small muted">{t('board.showingAll', { status: t(`status.${kindFilter}`) })}</span>}
              <Link href={buildUrl('/', { sort: search.sort })} className={s.resetLink}>{t('board.clearFilters')}</Link>
            </div>
          )}
        </div>
      </div>
      {isPending ? (
        <div className="page-skeleton" role="status" aria-label={t('common.loading')}>
          {[0, 1, 2].map((i) => <div key={i} className="skel-bar" style={{ height: 76 }} />)}
        </div>
      ) : isError && posts.length === 0 ? <div className={s.emptyWrap}><EmptyState title={t('errorBoundary.title')} body={t('errorBoundary.body')} action={<Button variant="secondary" onClick={() => refetch()}>{t('errorBoundary.retry')}</Button>} /></div>
          : posts.length === 0 ? (
            <div className={s.emptyWrap}>
              <EmptyState icon={filtered ? <SearchIcon size={18} /> : <SparkleIcon size={18} />}
                title={onlyMine ? t('board.mineEmptyTitle') : filtered ? t('board.noMatchTitle') : t('board.emptyTitle')}
                body={onlyMine ? t('board.mineEmptyBody') : filtered ? t('board.noMatchBody') : t('board.emptyBody')}
                action={filtered ? <Link href={buildUrl('/', { sort: search.sort })} className={buttonClass('secondary')}>{t('board.clearFilters')}</Link>
                  : <Link href="/new" className={buttonClass('primary')}><PlusIcon size={15} /><span>{t('board.shareIdea')}</span></Link>} />
            </div>
          ) : (
            <>
              <div className={s.listCard}>{posts.map((p) => <PostRow key={p.id} post={p} />)}</div>
              {hasNextPage && (
                <div className={s.more}>
                  {isFetchNextPageError && <p className="error-text small" role="alert">{t('board.loadMoreError')}</p>}
                  <Button variant="secondary" loading={isFetchingNextPage} onClick={() => fetchNextPage()}>
                    {isFetchNextPageError ? t('errorBoundary.retry') : t('board.loadMore')}
                  </Button>
                </div>
              )}
            </>
          )}
    </div>
  )
}
