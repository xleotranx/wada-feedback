import { useSuspenseQuery } from '@tanstack/react-query'
import { Link } from 'wouter'
import { changelogQuery } from '../api/queries'
import { buttonClass } from '../components/Button'
import { EmptyState } from '../components/EmptyState'
import { SparkleIcon } from '../components/Icons'
import { ImageGallery } from '../components/ImageGallery'
import { Markdown } from '../components/Markdown'
import { formatDate, postParam } from '../components/text'
import { useT } from '../i18n'
import { useDocumentTitle } from '../router'
import s from './changelog.module.css'

// Keep in sync with changelogLimit in internal/service/posts.go.
const CHANGELOG_LIMIT = 50

export function ChangelogPage() {
  const t = useT()
  const { data: posts } = useSuspenseQuery(changelogQuery)
  useDocumentTitle(t('changelog.pageTitle'))

  return (
    <div>
      <header className="page-head">
        <h1>{t('changelog.pageTitle')}</h1>
        <p className="lead">{t('changelog.lead')}</p>
      </header>

      {posts.length === 0 ? (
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
      ) : (
        <div className={s.list}>
          {posts.map((p) => (
            <article key={p.id} className={s.entry}>
              <div className={s.meta}>
                <span className={s.badge}>{t('changelog.published')}</span>
                {p.category && <span className={s.category}>{p.category.name}</span>}
                {p.changelogPublishedAt && (
                  <time className={s.date} dateTime={p.changelogPublishedAt}>
                    {formatDate(p.changelogPublishedAt)}
                  </time>
                )}
              </div>
              <h2 className={s.title}>
                <Link href={`/p/${postParam(p)}`}>{p.title}</Link>
              </h2>
              {p.response && (
                <div className={`${s.response} prose`}>
                  <Markdown text={p.response} />
                </div>
              )}
              <ImageGallery attachments={p.attachments} />
              <Link href={`/p/${postParam(p)}`} className={s.link}>
                {t('changelog.viewIdea')} →
              </Link>
            </article>
          ))}
          {posts.length === CHANGELOG_LIMIT && (
            <p className="muted small">{t('changelog.showingLatest', { n: CHANGELOG_LIMIT })}</p>
          )}
        </div>
      )}
    </div>
  )
}
