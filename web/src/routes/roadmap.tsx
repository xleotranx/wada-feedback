import { useSuspenseQuery } from '@tanstack/react-query'
import { Link } from 'wouter'
import { roadmapQuery } from '../api/queries'
import { STATUS_LABEL, type Post, type Status } from '../api/types'
import { CommentIcon } from '../components/Icons'
import { StatusBadge } from '../components/StatusBadge'
import { VoteButton } from '../components/VoteButton'
import { postParam } from '../components/text'
import { useDocumentTitle } from '../router'
import s from './roadmap.module.css'

export function RoadmapPage() {
  const { data } = useSuspenseQuery(roadmapQuery)
  useDocumentTitle('Roadmap')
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
              <span
                className={s.count}
                aria-label={`${col.posts.length} ${col.posts.length === 1 ? 'idea' : 'ideas'}`}
              >
                {col.posts.length}
              </span>
            </div>
            <div className={s.colBody}>
              {col.posts.length === 0 ? (
                <p className={`${s.empty} small`}>Nothing here right now.</p>
              ) : (
                col.posts.map((p) => (
                  <article key={p.id} className={s.card}>
                    <div className={s.cardMain}>
                      <Link href={`/p/${postParam(p)}`} className={s.title}>
                        {p.title}
                      </Link>
                      {p.comments > 0 && (
                        <span className={s.comments} aria-label={p.comments === 1 ? '1 comment' : `${p.comments} comments`}>
                          <CommentIcon size={12} />
                          <span>{p.comments}</span>
                        </span>
                      )}
                    </div>
                    <VoteButton post={p} size="sm" />
                  </article>
                ))
              )}
            </div>
          </section>
        ))}
      </div>
    </div>
  )
}
