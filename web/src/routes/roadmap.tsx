import { useSuspenseQuery } from '@tanstack/react-query'
import { createFileRoute, Link } from '@tanstack/react-router'
import { roadmapQuery } from '../api/queries'
import type { Post, Status } from '../api/types'
import { StatusBadge } from '../components/StatusBadge'
import { postParam } from '../components/text'
import s from './roadmap.module.css'

export const Route = createFileRoute('/roadmap')({
  loader: ({ context }) => context.queryClient.ensureQueryData(roadmapQuery),
  component: RoadmapPage,
})

function RoadmapPage() {
  const { data } = useSuspenseQuery(roadmapQuery)
  const columns: Array<{ status: Status; posts: Post[] }> = [
    { status: 'planned', posts: data.planned },
    { status: 'in_progress', posts: data.inProgress },
    { status: 'done', posts: data.done },
  ]
  return (
    <div>
      <h1>Roadmap</h1>
      <p className="muted" style={{ marginTop: 'var(--sp-1)' }}>
        What we&apos;ve planned, what we&apos;re working on, and what recently shipped.
      </p>

      <div className={s.grid}>
        {columns.map((col) => (
          <section key={col.status} className={s.col} aria-label={col.status}>
            <div className={s.colHead}>
              <StatusBadge status={col.status} />
              <span className={s.count}>{col.posts.length}</span>
            </div>
            {col.posts.length === 0 ? (
              <p className="muted small">Nothing here right now.</p>
            ) : (
              col.posts.map((p) => (
                <div key={p.id} className={s.card}>
                  <span className={s.votes}>▲ {p.votes}</span>
                  <Link to="/p/$postId" params={{ postId: postParam(p) }} className={s.title}>
                    {p.title}
                  </Link>
                </div>
              ))
            )}
          </section>
        ))}
      </div>
    </div>
  )
}
