import { useSuspenseQuery } from '@tanstack/react-query'
import { Link, Redirect } from 'wouter'
import { meQuery, notificationsQuery, useMarkNotificationsRead } from '../api/queries'
import { Button, buttonClass } from '../components/Button'
import { EmptyState } from '../components/EmptyState'
import { BellIcon } from '../components/Icons'
import { StatusBadge } from '../components/StatusBadge'
import { toast } from '../components/Toast'
import { Linkify, postParam, timeAgo } from '../components/text'
import { useT } from '../i18n'
import { useDocumentTitle } from '../router'
import s from './notifications.module.css'

// Keep in sync with LIMIT 50 in internal/store/queries/notifications.sql.
const NOTIFICATION_LIMIT = 50

export function NotificationsPage() {
  const { data: me } = useSuspenseQuery(meQuery)
  if (!me.user) {
    return <Redirect to="/signin?redirect=/notifications" replace />
  }
  return <NotificationList />
}

function NotificationList() {
  const t = useT()
  const { data } = useSuspenseQuery(notificationsQuery)
  const markRead = useMarkNotificationsRead()
  useDocumentTitle(t('notifications.pageTitle'))

  return (
    <div>
      <header className={`page-head ${s.head}`}>
        <div>
          <h1>{t('notifications.pageTitle')}</h1>
          <p className="lead">{t('notifications.lead')}</p>
        </div>
        {data.unread > 0 && (
          <Button
            variant="secondary"
            size="sm"
            loading={markRead.isPending}
            onClick={() => markRead.mutate(undefined, { onError: (err) => toast.error(err.message) })}
          >
            {t('notifications.markAllRead')}
          </Button>
        )}
      </header>

      {data.notifications.length === 0 ? (
        <EmptyState
          icon={<BellIcon size={18} />}
          title={t('notifications.emptyTitle')}
          body={t('notifications.emptyBody')}
          action={
            <Link href="/" className={buttonClass('secondary')}>
              {t('common.allIdeas')}
            </Link>
          }
        />
      ) : (
        <div className={s.list}>
          {data.notifications.map((n) => (
            <article key={n.id} className={n.read ? s.item : `${s.item} ${s.unread}`}>
              <span className={s.icon}>
                <BellIcon size={15} />
              </span>
              <div className={s.content}>
                <p className={s.line}>
                  {n.kind === 'status' ? (
                    n.status ? (
                      <>
                        <span>{t('notifications.status')}</span>{' '}
                        <StatusBadge status={n.status} name={n.statusName} kind={n.statusKind} /> <span>{t('notifications.on')}</span>{' '}
                      </>
                    ) : (
                      <>
                        <span>{t('notifications.response')}</span> <span>{t('notifications.on')}</span>{' '}
                      </>
                    )
                  ) : (
                    <>
                      <strong>{n.commentAuthor || t('notifications.someone')}</strong>{' '}
                      <span>{t('notifications.commented')}</span>{' '}
                    </>
                  )}
                  <Link href={`/p/${postParam({ id: n.postId, slug: n.postSlug })}`}>{n.postTitle}</Link>
                </p>
                {n.kind === 'comment' && n.commentBody && (
                  <p className={s.body}>
                    <Linkify text={n.commentBody} />
                  </p>
                )}
                <time className={s.time} dateTime={n.createdAt}>
                  {timeAgo(n.createdAt)}
                </time>
              </div>
              {!n.read && <span className={s.dot} aria-hidden="true" />}
            </article>
          ))}
          {data.notifications.length === NOTIFICATION_LIMIT && (
            <p className="muted small">{t('notifications.showingLatest', { n: NOTIFICATION_LIMIT })}</p>
          )}
        </div>
      )}
    </div>
  )
}
