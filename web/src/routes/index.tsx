import { useSuspenseInfiniteQuery } from '@tanstack/react-query'
import { createFileRoute, Link } from '@tanstack/react-router'
import { useEffect, useState } from 'react'
import { postsQuery } from '../api/queries'
import { isStatus, STATUSES, STATUS_LABEL, type BoardSearch, type Status } from '../api/types'
import { Button, buttonClass } from '../components/Button'
import { EmptyState } from '../components/EmptyState'
import { PostRow } from '../components/PostRow'
import s from './index.module.css'

export function validateBoardSearch(raw: Record<string, unknown>): BoardSearch {
  const out: BoardSearch = {}
  if (raw.sort === 'new' || raw.sort === 'top') out.sort = raw.sort
  if (isStatus(raw.status)) out.status = raw.status
  if (typeof raw.q === 'string' && raw.q.trim()) out.q = raw.q.trim()
  return out
}

export const Route = createFileRoute('/')({
  validateSearch: validateBoardSearch,
  loaderDeps: ({ search }) => search,
  loader: ({ context, deps }) => context.queryClient.ensureInfiniteQueryData(postsQuery(deps)),
  component: Board,
})

function Board() {
  const search = Route.useSearch()
  const sort = search.sort ?? 'top'
  const navigate = Route.useNavigate()
  const { data, hasNextPage, isFetchingNextPage, fetchNextPage } = useSuspenseInfiniteQuery(postsQuery(search))
  const posts = data.pages.flatMap((p) => p.posts)

  const [q, setQ] = useState(search.q ?? '')
  useEffect(() => setQ(search.q ?? ''), [search.q])
  useEffect(() => {
    const trimmed = q.trim() || undefined
    if (trimmed === search.q) return
    const t = setTimeout(() => {
      navigate({ search: (prev) => ({ ...prev, q: trimmed }), replace: true })
    }, 250)
    return () => clearTimeout(t)
  }, [q, search.q, navigate])

  const filtered = Boolean(search.status || search.q)

  return (
    <div>
      <section className={s.hero}>
        <div className={s.heroCopy}>
          <h1>What should we build next?</h1>
          <p className="lead">Share an idea or vote on what matters to you. We read every one.</p>
        </div>
        <Link to="/new" className={buttonClass('primary')}>
          Share an idea
        </Link>
      </section>

      <div className={s.toolbar}>
        <div className={s.segmented} role="group" aria-label="Sort ideas">
          <Link
            to="/"
            search={(prev) => ({ ...prev, sort: undefined })}
            className={sort === 'top' ? `${s.segment} ${s.segmentActive}` : s.segment}
            aria-current={sort === 'top' ? 'true' : undefined}
          >
            Top
          </Link>
          <Link
            to="/"
            search={(prev) => ({ ...prev, sort: 'new' })}
            className={sort === 'new' ? `${s.segment} ${s.segmentActive}` : s.segment}
            aria-current={sort === 'new' ? 'true' : undefined}
          >
            New
          </Link>
        </div>

        <div className={s.controls}>
          <label className="visually-hidden" htmlFor="status-filter">
            Filter by status
          </label>
          <select
            id="status-filter"
            className={s.select}
            value={search.status ?? ''}
            onChange={(e) => {
              const v = e.target.value
              navigate({ search: (prev) => ({ ...prev, status: isStatus(v) ? (v as Status) : undefined }) })
            }}
          >
            <option value="">All statuses</option>
            {STATUSES.map((st) => (
              <option key={st} value={st}>
                {STATUS_LABEL[st]}
              </option>
            ))}
          </select>

          <label className="visually-hidden" htmlFor="board-search">
            Search ideas
          </label>
          <input
            id="board-search"
            type="search"
            className={s.search}
            placeholder="Search ideas"
            value={q}
            onChange={(e) => setQ(e.target.value)}
          />
        </div>
      </div>

      {posts.length === 0 ? (
        <div className={s.emptyWrap}>
          <EmptyState
            title={filtered ? 'No matching ideas.' : 'No ideas yet.'}
            body={filtered ? 'Try another search, or share a new idea.' : 'Be the first to share what we should build.'}
            action={
              filtered ? (
                <Link to="/" search={{ sort: search.sort }} className={buttonClass('secondary')}>
                  Clear filters
                </Link>
              ) : (
                <Link to="/new" className={buttonClass('primary')}>
                  Share an idea
                </Link>
              )
            }
          />
        </div>
      ) : (
        <div>
          {posts.map((p) => (
            <PostRow key={p.id} post={p} />
          ))}
          {hasNextPage && (
            <div className={s.more}>
              <Button variant="secondary" loading={isFetchingNextPage} onClick={() => fetchNextPage()}>
                Load more
              </Button>
            </div>
          )}
        </div>
      )}
    </div>
  )
}
