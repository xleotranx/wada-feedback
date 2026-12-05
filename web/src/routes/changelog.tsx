import { useSuspenseQuery } from '@tanstack/react-query'
import { Suspense } from 'react'
import { Link } from 'wouter'
import { changelogQuery } from '../api/queries'
import { buttonClass } from '../components/Button'
import { EmptyState } from '../components/EmptyState'
import { SparkleIcon } from '../components/Icons'
import { ImageGallery } from '../components/ImageGallery'
import { Markdown } from '../components/Markdown'
import { formatDate, postParam } from '../components/text'
import { useT } from '../i18n'
import { buildUrl, useDocumentTitle } from '../router'
import s from './changelog.module.css'

// Keep in sync with changelogLimit in internal/service/posts.go.
const CHANGELOG_LIMIT = 50

export function ChangelogPage() {
  const t = useT()
  useDocumentTitle(t('changelog.pageTitle'))

  return (
    <div>
      <header className="page-head">
        <h1>{t('changelog.pageTitle')}</h1>
        <p className="lead">{t('changelog.lead')}</p>
      </header>

      <Suspense fallback={<ChangelogSkeleton />}>
        <ChangelogFeed />
      </Suspense>
    </div>
  )
}

function ChangelogFeed() {
  const t = useT()
  const { data: posts } = useSuspenseQuery(changelogQuery)

  if (posts.length === 0) {
    return (
      <EmptyState
        icon={<SparkleIcon size={18} />}
        title={t('changelog.emptyTitle')}
        body={t('changelog.emptyBody')}
        action={
          <Link href="/" className={buttonClass('secondary')}>
            {t('common.allIdeas')}
          </Link>
        }
      />
    )
  }

  return (
    <div className={s.list}>
      {posts.map((p) => (
        <article key={p.id} className={s.entry}>
          {(p.changelogPublishedAt || p.category) && (
            <div className={s.meta}>
              {p.changelogPublishedAt && (
                <time className={s.date} dateTime={p.changelogPublishedAt}>
                  {formatDate(p.changelogPublishedAt)}
                </time>
              )}
              {p.category && (
                <>
                  {p.changelogPublishedAt && (
                    <span className={s.dot} aria-hidden="true">
                      ·
                    </span>
                  )}
                  <span className={s.category}>{p.category.name}</span>
                </>
              )}
            </div>
          )}
          <h2 className={s.title}>
            <Link href={`/p/${postParam(p)}`}>{p.title}</Link>
          </h2>
          {p.response && (
            <div className={`${s.response} prose`}>
              <Markdown text={p.response} />
            </div>
          )}
          <ImageGallery attachments={p.attachments} />
        </article>
      ))}
      {posts.length === CHANGELOG_LIMIT && (
        <p className="muted small">
          {t('changelog.showingLatest', { n: CHANGELOG_LIMIT })}{' '}
          <Link href={buildUrl('/', { statusKind: 'done', sort: 'new' })}>
            {t('roadmap.allShipped')} →
          </Link>
        </p>
      )}
    </div>
  )
}

function ChangelogSkeleton() {
  const t = useT()
  return (
    <div className={s.list} aria-busy="true" aria-label={t('common.loading')}>
      {[0, 1].map((i) => (
        <div key={i} className={s.entry}>
          <div className="skel-bar" style={{ width: 120, height: 12 }} />
          <div className="skel-bar" style={{ width: '55%', height: 20, marginTop: 10 }} />
          <div className="skel-bar" style={{ width: '92%', height: 14, marginTop: 14 }} />
          <div className="skel-bar" style={{ width: '70%', height: 14, marginTop: 8 }} />
        </div>
      ))}
    </div>
  )
}
