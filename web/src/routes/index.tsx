import { useInfiniteQuery, useSuspenseQuery } from '@tanstack/react-query'
import { useEffect, useMemo, useRef, useState } from 'react'
import { Link, useLocation } from 'wouter'
import { meQuery, postsQuery } from '../api/queries'
import { DEFAULT_STATUSES, isStatus, isStatusKind, type BoardSearch } from '../api/types'
import { Button, buttonClass } from '../components/Button'
import { EmptyState } from '../components/EmptyState'
import { fieldClass } from '../components/Field'
import { PlusIcon, SearchIcon, SlidersIcon, SparkleIcon, XIcon } from '../components/Icons'
import { PostRow } from '../components/PostRow'
import { draftKey, loadDraft } from '../draft'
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
  const [, navigate] = useLocation()
  const { data: me } = useSuspenseQuery(meQuery)
  const categories = me.site?.categories ?? []
  const statuses = me.site?.statuses?.length ? me.site.statuses : DEFAULT_STATUSES
  const status = statuses.some((st) => st.slug === search.status) ? search.status : undefined
  const category = categories.some((cat) => cat.slug === search.category) ? search.category : undefined
  const querySearch = { ...search, status, category }
  const { data, isPending, isError, refetch, hasNextPage, isFetchingNextPage, isFetchNextPageError, fetchNextPage } = useInfiniteQuery(postsQuery(querySearch))
  const posts = data?.pages.flatMap((page) => page.posts) ?? []

  const searchRef = useRef<HTMLInputElement>(null)
  const [q, setQ] = useState(search.q ?? '')
  const filterCount = Number(Boolean(status || search.statusKind)) + Number(Boolean(category))
  const customView = filterCount > 0 || Boolean(search.sort && search.sort !== 'top')
  const [showFilters, setShowFilters] = useState(customView)
  const filtered = Boolean(filterCount || search.q)
  const hasDraft = Boolean(loadDraft(draftKey(me.user?.id)))

  useDocumentTitle(t('board.pageTitle'))
  useEffect(() => setQ(search.q ?? ''), [search.q])
  useEffect(() => {
    const trimmed = q.trim() || undefined
    if (trimmed === search.q) return
    const timer = setTimeout(() => navigate(buildUrl('/', { ...search, status, category, q: trimmed }), { replace: true }), 250)
    return () => clearTimeout(timer)
  }, [q, search, status, category, navigate])
  useEffect(() => {
    if (status !== search.status || category !== search.category) {
      navigate(buildUrl('/', { ...search, status, category }), { replace: true })
    }
  }, [search, status, category, navigate])
  useEffect(() => {
    const onKeyDown = (e: KeyboardEvent) => {
      if (e.key !== '/' || e.metaKey || e.ctrlKey || e.altKey) return
      const target = e.target as HTMLElement | null
      if (target?.matches('input, textarea, select') || target?.isContentEditable) return
      if (document.querySelector('[role="dialog"][aria-modal="true"]')) return
      e.preventDefault()
      searchRef.current?.focus()
    }
    window.addEventListener('keydown', onKeyDown)
    return () => window.removeEventListener('keydown', onKeyDown)
  }, [])

  const boardHref = (over: Partial<BoardSearch>) => buildUrl('/', { ...querySearch, q: q.trim(), ...over })

  function clearSearch() {
    setQ('')
    navigate(boardHref({ q: undefined }), { replace: true })
    searchRef.current?.focus()
  }

  function clearFilters() {
    setQ('')
    navigate(boardHref({ status: undefined, statusKind: undefined, category: undefined, q: undefined }))
    searchRef.current?.focus()
  }

  return (
    <div>
      <section className={s.hero}>
        <div>
          <h1>{me.site?.heroTitle?.trim() || t('board.heroTitle')}</h1>
          <p className="lead">{me.site?.heroLead?.trim() || t('board.heroLead')}</p>
        </div>
        <Link href="/new" className={`${buttonClass('primary')} ${s.share}`}>
          <PlusIcon size={17} /><span>{t(hasDraft ? 'board.continueDraft' : 'board.shareIdea')}</span>
        </Link>
      </section>

      <section className={s.board} aria-label={t('board.pageTitle')}>
        {me.user && (
          <nav className={s.views} aria-label={t('board.ideaViews')}>
            <Link href={boardHref({ mine: undefined })} aria-current={!search.mine ? 'page' : undefined}>{t('common.allIdeas')}</Link>
            <Link href={boardHref({ mine: '1' })} aria-current={search.mine ? 'page' : undefined}>{t('header.myIdeas')}</Link>
          </nav>
        )}

        <div className={s.toolbar}>
          <div className={s.searchWrap}>
            <SearchIcon size={17} className={s.searchIcon} />
            <label className="visually-hidden" htmlFor="board-search">{t('board.searchLabel')}</label>
            <input ref={searchRef} id="board-search" type="search" className={`${fieldClass} ${s.search}`} placeholder={t('board.searchPlaceholder')}
              value={q} onChange={(e) => setQ(e.target.value)}
              onKeyDown={(e) => {
                if (e.key === 'Escape') {
                  if (q) clearSearch()
                  else searchRef.current?.blur()
                }
              }} />
            {q ? (
              <button type="button" className={s.clearSearch} onClick={clearSearch} aria-label={t('board.clearSearch')}><XIcon size={16} /></button>
            ) : <kbd className={`kbd ${s.searchKbd}`} aria-hidden="true">/</kbd>}
          </div>
          <Button variant="secondary" className={s.filtersButton} aria-expanded={showFilters} aria-controls="board-filters" onClick={() => setShowFilters(!showFilters)}>
            <SlidersIcon size={16} /><span>{t('board.filters')}</span>
            {filterCount > 0 && <span className={s.filterCount}>{filterCount}</span>}
          </Button>
        </div>

        <div id="board-filters" className={s.filters} hidden={!showFilters}>
          <label>
            {t('board.sortGroup')}
            <select className={fieldClass} value={search.sort ?? 'top'} onChange={(e) => {
              const { sort } = validateBoardSearch({ sort: e.target.value })
              navigate(boardHref({ sort: sort === 'top' ? undefined : sort }))
            }}>
              <option value="top">{t('board.top')}</option>
              <option value="new">{t('board.new')}</option>
              <option value="trending">{t('board.trending')}</option>
            </select>
          </label>
          <label>
            {t('board.filterStatus')}
            <select className={fieldClass} value={search.statusKind ? `kind:${search.statusKind}` : status ?? ''} onChange={(e) =>
              navigate(boardHref({ status: e.target.value || undefined, statusKind: undefined }))}>
              <option value="">{t('board.allStatuses')}</option>
              {search.statusKind && <option value={`kind:${search.statusKind}`} disabled>{t('board.showingAll', { status: t(`status.${search.statusKind}`) })}</option>}
              {statuses.map((st) => <option key={st.slug} value={st.slug}>{st.name.trim() || t(`status.${st.kind}`)}</option>)}
            </select>
          </label>
          {categories.length > 0 && (
            <label>
              {t('board.filterCategory')}
              <select className={fieldClass} value={category ?? ''} onChange={(e) => navigate(boardHref({ category: e.target.value || undefined }))}>
                <option value="">{t('board.allCategories')}</option>
                {categories.map((cat) => <option key={cat.id} value={cat.slug}>{cat.name}</option>)}
              </select>
            </label>
          )}
          {filtered && posts.length > 0 && <Button variant="ghost" onClick={clearFilters}>{t('board.clearFilters')}</Button>}
        </div>

        <div aria-busy={isPending}>
          {isPending ? (
            <div className="page-skeleton" role="status" aria-label={t('common.loading')}>
              {[0, 1, 2].map((i) => <div key={i} className={`skel-bar ${s.skeletonRow}`} />)}
            </div>
          ) : isError && posts.length === 0 ? (
            <EmptyState title={t('errorBoundary.title')} body={t('board.loadError')}
              action={<Button variant="secondary" onClick={() => refetch()}>{t('errorBoundary.retry')}</Button>} />
          ) : posts.length === 0 ? (
            <EmptyState icon={filtered ? <SearchIcon size={18} /> : <SparkleIcon size={18} />}
              title={filtered ? t('board.noMatchTitle') : search.mine ? t('board.mineEmptyTitle') : t('board.emptyTitle')}
              body={filtered ? t('board.noMatchBody') : search.mine ? t(me.user ? 'board.mineEmptyBody' : 'board.mineSignIn') : t('board.emptyBody')}
              action={filtered ? <Button variant="secondary" onClick={clearFilters}>{t('board.clearFilters')}</Button> :
                search.mine && !me.user ? <Link href={buildUrl('/signin', { redirect: boardHref({}) })} className={buttonClass('secondary')}>{t('common.signIn')}</Link> : undefined} />
          ) : (
            <>
              <div className={s.listCard}>{posts.map((post) => <PostRow key={post.id} post={post} />)}</div>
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
      </section>
    </div>
  )
}
