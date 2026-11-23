import { useSuspenseQuery } from '@tanstack/react-query'
import { createFileRoute, Link } from '@tanstack/react-router'
import { roadmapQuery } from '../api/queries'
import { STATUS_LABEL, type Post, type Status } from '../api/types'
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
    <div className="wide">
      <header className="page-head">
        <h1>Roadmap</h1>
        <p className="lead">What we&apos;ve planned, what we&apos;re working on, and what recently shipped.</p>
      </header>

      <div className={s.grid}>
        {columns.map((col) => (
          <section key={col.status} className={s.col} aria-label={STATUS_LABEL[col.status]}>
            <div className={s.colHead}>
              <StatusBadge status={col.status} />
              <span className={s.count}>{col.posts.length}</span>
            </div>
            {col.posts.length === 0 ? (
              <p className={`${s.empty} small`}>Nothing here right now.</p>
            ) : (
              col.posts.map((p) => (
                <Link key={p.id} to="/p/$postId" params={{ postId: postParam(p) }} className={s.card}>
                  <span className={s.votes}>
                    <span aria-hidden="true">▲</span> {p.votes}
                  </span>
                  <span className={s.title}>{p.title}</span>
                </Link>
              ))
            )}
          </section>
        ))}
      </div>
    </div>
  )
}
