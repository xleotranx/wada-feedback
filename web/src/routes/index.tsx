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
  const knownStatus = !search.status || statuses.some((s) => s.slug === search.status)
  // A shared link to a deleted status should not 400 the board; drop it once
  // and keep the rest of the filters.
  const querySearch = knownStatus ? search : { ...search, status: undefined }
  const { data, isPending, isError, refetch, hasNextPage, isFetchingNextPage, isFetchNextPageError, fetchNextPage } =
    useInfiniteQuery(postsQuery(querySearch))
  const posts = data?.pages.flatMap((p) => p.posts) ?? []

  const searchRef = useRef<HTMLInputElement>(null)
  const [q, setQ] = useState(search.q ?? '')
  useEffect(() => setQ(search.q ?? ''), [search.q])
  useEffect(() => {
    const trimmed = q.trim() || undefined
    if (trimmed === search.q) return
    const timer = setTimeout(() => {
      navigate(
        buildUrl('/', {
          mine: search.mine,
          sort: search.sort,
          status: search.status,
          statusKind: search.statusKind,
          category: search.category,
          q: trimmed,
        }),
        { replace: true },
      )
    }, 250)
    return () => clearTimeout(timer)
  }, [q, search.q, search.sort, search.status, search.statusKind, search.category, search.mine, navigate])

  // A topic link can outlive its topic (deleted or renamed). Once the category
  // list is known, drop the unknown slug rather than showing an empty board
  // while the picker claims "all topics".
  useEffect(() => {
    if (!me?.site || !search.category) return
    if (categories.some((c) => c.slug === search.category)) return
    navigate(
      buildUrl('/', {
          mine: search.mine,
        sort: search.sort,
        status: search.status,
        statusKind: search.statusKind,
        q: search.q,
      }),
      { replace: true },
    )
  }, [me?.site, categories, search.category, search.sort, search.status, search.statusKind, search.q, search.mine, navigate])

  useEffect(() => {
    if (!me?.site || !search.status || knownStatus) return
    navigate(
      buildUrl('/', {
          mine: search.mine,
        sort: search.sort,
        statusKind: search.statusKind,
        category: search.category,
        q: search.q,
      }),
      { replace: true },
    )
  }, [me?.site, search.status, knownStatus, search.sort, search.statusKind, search.category, search.q, search.mine, navigate])

  useEffect(() => {
    function onKeyDown(e: KeyboardEvent) {
      if (e.key !== '/' || e.metaKey || e.ctrlKey || e.altKey) return
      const target = e.target as HTMLElement | null
      if (
        target &&
        (target.tagName === 'INPUT' ||
          target.tagName === 'TEXTAREA' ||
          target.tagName === 'SELECT' ||
          target.isContentEditable)
      ) {
        return
      }
      if (document.querySelector('[role="dialog"][aria-modal="true"]')) return
      e.preventDefault()
      searchRef.current?.focus()
    }
    window.addEventListener('keydown', onKeyDown)
    return () => window.removeEventListener('keydown', onKeyDown)
  }, [])

  const kindFilter = search.statusKind
  const filtered = Boolean(search.status || kindFilter || search.category || search.q || search.mine)
  // Only the Mine toggle is on: an empty list means "nothing yet", not "no match".
  const onlyMine = Boolean(search.mine) && !search.status && !kindFilter && !search.category && !search.q
  const activeCategory = categories.some((c) => c.slug === search.category) ? (search.category ?? '') : ''
  useDocumentTitle(t('board.pageTitle'))

  const heroTitle = me?.site?.heroTitle?.trim() || t('board.heroTitle')
  const heroLead = me?.site?.heroLead?.trim() || t('board.heroLead')

  return (
    <div>
      <section className={s.hero}>
        <div className={s.heroCopy}>
          <h1>{heroTitle}</h1>
          <p className="lead">{heroLead}</p>
        </div>
        <Link href="/new" className={buttonClass('primary')}>
          <PlusIcon size={15} />
          <span>{t('board.shareIdea')}</span>
        </Link>
      </section>

      <h2 className="visually-hidden">{t('common.allIdeas')}</h2>

      <div className={s.toolbar}>
        <div className={s.toolbarTop}>
          <div className={s.toolbarControls}>
            <div className={s.segmented} role="group" aria-label={t('board.sortGroup')}>
              <Link
                href={buildUrl('/', { mine: search.mine, status: search.status, statusKind: kindFilter, category: search.category, q: search.q })}
                className={sort === 'top' ? `${s.segment} ${s.segmentActive}` : s.segment}
                aria-current={sort === 'top' ? 'true' : undefined}
              >
                {t('board.top')}
              </Link>
              <Link
                href={buildUrl('/', {
          mine: search.mine,
                  sort: 'new',
                  status: search.status,
                  statusKind: kindFilter,
                  category: search.category,
                  q: search.q,
                })}
                className={sort === 'new' ? `${s.segment} ${s.segmentActive}` : s.segment}
                aria-current={sort === 'new' ? 'true' : undefined}
              >
                {t('board.new')}
              </Link>
              <Link
                href={buildUrl('/', {
                  mine: search.mine,
                  sort: 'trending',
                  status: search.status,
                  statusKind: kindFilter,
                  category: search.category,
                  q: search.q,
                })}
                className={sort === 'trending' ? `${s.segment} ${s.segmentActive}` : s.segment}
                aria-current={sort === 'trending' ? 'true' : undefined}
                title={t('board.trendingHint')}
              >
                {t('board.trending')}
              </Link>
            </div>

            {categories.length > 0 && (
              <div className={s.topicFilter}>
                <select
                  id="board-topic"
                  className={activeCategory ? `${s.topicSelect} ${s.topicSelectActive}` : s.topicSelect}
                  aria-label={t('board.filterCategory')}
                  value={activeCategory}
                  onChange={(e) =>
                    navigate(
                      buildUrl('/', {
          mine: search.mine,
                        sort: search.sort,
                        status: search.status,
                        statusKind: kindFilter,
                        category: e.target.value || undefined,
                        q: search.q,
                      }),
                    )
                  }
                >
                  <option value="">{t('board.allCategories')}</option>
                  {categories.map((cat) => (
                    <option key={cat.id} value={cat.slug}>
                      {cat.name}
                    </option>
                  ))}
                </select>
                <ChevronDownIcon size={13} className={s.topicChevron} />
              </div>
            )}
          </div>

          <div className={s.searchWrap}>
            <SearchIcon size={15} className={s.searchIcon} />
            <label className="visually-hidden" htmlFor="board-search">
              {t('board.searchLabel')}
            </label>
            <input
              ref={searchRef}
              id="board-search"
              type="search"
              className={s.search}
              placeholder={t('board.searchPlaceholder')}
              value={q}
              onChange={(e) => setQ(e.target.value)}
              onKeyDown={(e) => {
                if (e.key === 'Escape') {
                  if (q) setQ('')
                  else searchRef.current?.blur()
                }
              }}
            />
            {q ? (
              <button
                type="button"
                className={s.clearBtn}
                onClick={() => {
                  setQ('')
                  searchRef.current?.focus()
                }}
                aria-label={t('board.clearSearch')}
              >
                <XIcon size={13} />
              </button>
            ) : (
              <kbd className={`kbd ${s.searchKbd}`} aria-hidden="true">
                /
              </kbd>
            )}
          </div>
        </div>

        <div className={s.statusBar}>
          <nav className={s.chipRow} aria-label={t('board.filterStatus')}>
            {me?.user && (
              <>
                <Link
                  href={buildUrl('/', {
                    mine: search.mine ? undefined : '1',
                    sort: search.sort,
                    status: search.status,
                    statusKind: kindFilter,
                    category: search.category,
                    q: search.q,
                  })}
                  className={search.mine ? `${s.chip} ${s.chipActive}` : s.chip}
                  aria-current={search.mine ? 'true' : undefined}
                  title={t('board.mineHint')}
                >
                  {t('board.mine')}
                </Link>
                <span className={s.chipDivider} aria-hidden="true" />
              </>
            )}
            <Link
              href={buildUrl('/', { mine: search.mine, sort: search.sort, category: search.category, q: search.q })}
              className={!search.status && !kindFilter ? `${s.chip} ${s.chipActive}` : s.chip}
              aria-current={!search.status && !kindFilter ? 'true' : undefined}
            >
              {t('board.all')}
            </Link>
            {statuses.map((st) => {
              const isActive = search.status === st.slug
              return (
                <Link
                  key={st.slug}
                  href={buildUrl('/', {
          mine: search.mine,
                    sort: search.sort,
                    status: st.slug,
                    category: search.category,
                    q: search.q,
                  })}
                  className={isActive ? `${s.chip} ${s.chipActive}` : s.chip}
                  aria-current={isActive ? 'true' : undefined}
                >
                  <span className={`${s.statusDot} ${s[st.kind]}`} aria-hidden="true" />
                  <span>{st.name.trim() || t(`status.${st.kind}`)}</span>
                </Link>
              )
            })}
          </nav>

          {filtered && (
            <div className={s.filterReset}>
              {kindFilter && (
                <span className="small muted">{t('board.showingAll', { status: t(`status.${kindFilter}`) })}</span>
              )}
              <Link href={buildUrl('/', { sort: search.sort })} className={s.resetLink}>
                {t('board.clearFilters')}
              </Link>
            </div>
          )}
        </div>
      </div>

      {isPending ? (
        <p className="muted" role="status">
          {t('common.loading')}
        </p>
      ) : isError ? (
        <div className={s.emptyWrap}>
          <EmptyState
            title={t('errorBoundary.title')}
            body={t('errorBoundary.body')}
            action={
              <Button variant="secondary" onClick={() => refetch()}>
                {t('errorBoundary.retry')}
              </Button>
            }
          />
        </div>
      ) : posts.length === 0 ? (
        <div className={s.emptyWrap}>
          <EmptyState
            icon={filtered ? <SearchIcon size={18} /> : <SparkleIcon size={18} />}
            title={onlyMine ? t('board.mineEmptyTitle') : filtered ? t('board.noMatchTitle') : t('board.emptyTitle')}
            body={onlyMine ? t('board.mineEmptyBody') : filtered ? t('board.noMatchBody') : t('board.emptyBody')}
            action={
              filtered ? (
                <Link href={buildUrl('/', { sort: search.sort })} className={buttonClass('secondary')}>
                  {t('board.clearFilters')}
                </Link>
              ) : (
                <Link href="/new" className={buttonClass('primary')}>
                  <PlusIcon size={15} />
                  <span>{t('board.shareIdea')}</span>
                </Link>
              )
            }
          />
        </div>
      ) : (
        <>
          <div className={s.listCard}>
            {posts.map((p) => (
              <PostRow key={p.id} post={p} />
            ))}
          </div>
          {hasNextPage && (
            <div className={s.more}>
              {isFetchNextPageError && (
                <p className="error-text small" role="alert">
                  {t('board.loadMoreError')}
                </p>
              )}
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
