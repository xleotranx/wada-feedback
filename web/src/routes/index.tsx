import { useInfiniteQuery, useSuspenseQuery } from '@tanstack/react-query'
import { useEffect, useMemo, useRef, useState } from 'react'
import { Link, useLocation } from 'wouter'
import { meQuery, postsQuery } from '../api/queries'
import { DEFAULT_STATUSES, isStatus, isStatusKind, type BoardSearch } from '../api/types'
import { Button, buttonClass } from '../components/Button'
import { EmptyState } from '../components/EmptyState'
import { ChevronDownIcon, PlusIcon, SearchIcon, SparkleIcon, XIcon } from '../components/Icons'
import { PostRow } from '../components/PostRow'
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
  useDocumentTitle(t('board.pageTitle'))

  const boardHref = (over: Partial<BoardSearch>) => buildUrl('/', { mine: search.mine, sort: search.sort, status: search.status, statusKind: kindFilter, category: search.category, q: search.q, ...over })

  return (
    <div>
      <section className={s.hero}>
        <div className={s.heroCopy}>
          <h1>{me?.site?.heroTitle?.trim() || t('board.heroTitle')}</h1>
          <p className="lead">{me?.site?.heroLead?.trim() || t('board.heroLead')}</p>
        </div>
        <Link href="/new" className={buttonClass('primary')}><PlusIcon size={15} /><span>{t('board.shareIdea')}</span></Link>
      </section>
      <h2 className="visually-hidden">{t('common.allIdeas')}</h2>
      <div className={s.toolbar}>
        <div className={s.toolbarTop}>
          <div className={s.toolbarControls}>
            <div className={s.segmented} role="group" aria-label={t('board.sortGroup')}>
              {([['top', undefined, 'board.top'], ['new', 'new', 'board.new'], ['trending', 'trending', 'board.trending']] as const).map(([key, param, label]) => (
                <Link key={key} href={boardHref({ sort: param })} className={sort === key ? `${s.segment} ${s.segmentActive}` : s.segment}
                  aria-current={sort === key ? 'true' : undefined} title={key === 'trending' ? t('board.trendingHint') : undefined}>{t(label)}</Link>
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
            {me?.user && (
              <>
                <Link href={boardHref({ mine: search.mine ? undefined : '1' })} className={search.mine ? `${s.chip} ${s.chipActive}` : s.chip}
                  aria-current={search.mine ? 'true' : undefined} title={t('board.mineHint')}>{t('board.mine')}</Link>
                <span className={s.chipDivider} aria-hidden="true" />
              </>
            )}
            <Link href={boardHref({ status: undefined, statusKind: undefined })} className={!search.status && !kindFilter ? `${s.chip} ${s.chipActive}` : s.chip}
              aria-current={!search.status && !kindFilter ? 'true' : undefined}>{t('board.all')}</Link>
            {statuses.map((st) => (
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
