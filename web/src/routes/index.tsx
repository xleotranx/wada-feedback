import { useQuery, useSuspenseInfiniteQuery } from '@tanstack/react-query'
import { useEffect, useMemo, useRef, useState } from 'react'
import { Link, useLocation } from 'wouter'
import { meQuery, postsQuery } from '../api/queries'
import { isStatus, STATUSES, type BoardSearch } from '../api/types'
import { Button, buttonClass } from '../components/Button'
import { EmptyState } from '../components/EmptyState'
import { PlusIcon, SearchIcon, SparkleIcon, XIcon } from '../components/Icons'
import { PostRow } from '../components/PostRow'
import { useT } from '../i18n'
import { buildUrl, useDocumentTitle, useSearchParams } from '../router'
import s from './index.module.css'

export function validateBoardSearch(raw: Record<string, unknown>): BoardSearch {
  const out: BoardSearch = {}
  if (raw.sort === 'new' || raw.sort === 'top') out.sort = raw.sort
  if (isStatus(raw.status)) out.status = raw.status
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
  const { data: me } = useQuery(meQuery)
  const categories = me?.site?.categories ?? []
  const { data, hasNextPage, isFetchingNextPage, isFetchNextPageError, fetchNextPage } =
    useSuspenseInfiniteQuery(postsQuery(search))
  const posts = data.pages.flatMap((p) => p.posts)

  const searchRef = useRef<HTMLInputElement>(null)
  const [q, setQ] = useState(search.q ?? '')
  useEffect(() => setQ(search.q ?? ''), [search.q])
  useEffect(() => {
    const trimmed = q.trim() || undefined
    if (trimmed === search.q) return
    const timer = setTimeout(() => {
      navigate(
        buildUrl('/', { sort: search.sort, status: search.status, category: search.category, q: trimmed }),
        { replace: true },
      )
    }, 250)
    return () => clearTimeout(timer)
  }, [q, search.q, search.sort, search.status, search.category, navigate])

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
      e.preventDefault()
      searchRef.current?.focus()
    }
    window.addEventListener('keydown', onKeyDown)
    return () => window.removeEventListener('keydown', onKeyDown)
  }, [])

  const filtered = Boolean(search.status || search.category || search.q)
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
          <div className={s.segmented} role="group" aria-label={t('board.sortGroup')}>
            <Link
              href={buildUrl('/', { status: search.status, category: search.category, q: search.q })}
              className={sort === 'top' ? `${s.segment} ${s.segmentActive}` : s.segment}
              aria-current={sort === 'top' ? 'true' : undefined}
            >
              {t('board.top')}
            </Link>
            <Link
              href={buildUrl('/', { sort: 'new', status: search.status, category: search.category, q: search.q })}
              className={sort === 'new' ? `${s.segment} ${s.segmentActive}` : s.segment}
              aria-current={sort === 'new' ? 'true' : undefined}
            >
              {t('board.new')}
            </Link>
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

        {/* Two filter dimensions, one labelled rail: the label names the group,
            the chips are the values. */}
        <div className={s.filters}>
          <span className={s.filterLabel} aria-hidden="true">
            {t('board.statusLabel')}
          </span>
          <nav className={s.chipRow} aria-label={t('board.filterStatus')}>
            <Link
              href={buildUrl('/', { sort: search.sort, category: search.category, q: search.q })}
              className={!search.status ? `${s.chip} ${s.chipActive}` : s.chip}
              aria-current={!search.status ? 'true' : undefined}
            >
              {t('board.all')}
            </Link>
            {STATUSES.map((st) => {
              const isActive = search.status === st
              return (
                <Link
                  key={st}
                  href={buildUrl('/', { sort: search.sort, status: st, category: search.category, q: search.q })}
                  className={isActive ? `${s.chip} ${s.chipActive}` : s.chip}
                  aria-current={isActive ? 'true' : undefined}
                >
                  <span className={`${s.statusDot} ${s[st]}`} aria-hidden="true" />
                  <span>{t(`status.${st}`)}</span>
                </Link>
              )
            })}
          </nav>

          {categories.length > 0 && (
            <>
              <span className={s.filterLabel} aria-hidden="true">
                {t('board.topicLabel')}
              </span>
              <nav className={s.chipRow} aria-label={t('board.filterCategory')}>
                <Link
                  href={buildUrl('/', { sort: search.sort, status: search.status, q: search.q })}
                  className={!search.category ? `${s.chip} ${s.chipActive}` : s.chip}
                  aria-current={!search.category ? 'true' : undefined}
                >
                  {t('board.allCategories')}
                </Link>
                {categories.map((cat) => {
                  const isActive = search.category === cat.slug
                  return (
                    <Link
                      key={cat.id}
                      href={buildUrl('/', {
                        sort: search.sort,
                        status: search.status,
                        category: cat.slug,
                        q: search.q,
                      })}
                      className={isActive ? `${s.chip} ${s.chipActive}` : s.chip}
                      aria-current={isActive ? 'true' : undefined}
                    >
                      <span>{cat.name}</span>
                    </Link>
                  )
                })}
              </nav>
            </>
          )}
        </div>
      </div>

      {posts.length === 0 ? (
        <div className={s.emptyWrap}>
          <EmptyState
            icon={filtered ? <SearchIcon size={18} /> : <SparkleIcon size={18} />}
            title={filtered ? t('board.noMatchTitle') : t('board.emptyTitle')}
            body={filtered ? t('board.noMatchBody') : t('board.emptyBody')}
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
              {isFetchNextPageError && <p className="error-text small">{t('board.loadMoreError')}</p>}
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
