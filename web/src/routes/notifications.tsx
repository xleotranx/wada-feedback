import { useSuspenseInfiniteQuery, useSuspenseQuery } from '@tanstack/react-query'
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

export function NotificationsPage() {
  const { data: me } = useSuspenseQuery(meQuery)
  if (!me.user) return <Redirect to="/signin?redirect=/notifications" replace />
  return <NotificationList />
}

function NotificationList() {
  const t = useT()
  const { data, hasNextPage, fetchNextPage, isFetchingNextPage } = useSuspenseInfiniteQuery(notificationsQuery)
  const markRead = useMarkNotificationsRead()
  const notes = data.pages.flatMap((page) => page.notifications), unread = data.pages[0]?.unread ?? 0
  const groups = [
    { key: 'unread', label: t('notifications.unreadGroup'), notes: notes.filter((n) => !n.read) },
    { key: 'read', label: t('notifications.earlierGroup'), notes: notes.filter((n) => n.read) },
  ].filter((group) => group.notes.length > 0)
  useDocumentTitle(t('notifications.pageTitle'))
  return (
    <div>
      <header className={`page-head ${s.head}`}>
        <div><h1>{t('notifications.pageTitle')}</h1><p className="lead">{t('notifications.lead')}</p></div>
        {unread > 0 && (
          <Button variant="secondary" size="sm" loading={markRead.isPending}
            onClick={() => markRead.mutate(undefined, { onError: (err) => toast.error(err.message) })}>
            {t('notifications.markAllRead')}
          </Button>
        )}
      </header>
      {notes.length === 0 ? (
        <EmptyState icon={<BellIcon size={18} />} title={t('notifications.emptyTitle')} body={t('notifications.emptyBody')}
          action={<Link href="/" className={buttonClass('secondary')}>{t('common.allIdeas')}</Link>} />
      ) : (
        <div>
          {groups.map((group) => (
            <section key={group.key} className={s.group} aria-labelledby={`notes-${group.key}`}>
              <h2 id={`notes-${group.key}`} className={s.groupTitle}>{group.label}</h2>
              <ul className={s.list}>
                {group.notes.map((n) => (
                  <li key={n.id} className={n.read ? s.item : `${s.item} ${s.unread}`}>
                    <span className={s.icon}><BellIcon size={15} /></span>
                    <div className={s.content}>
                      <p className={s.line}>
                        {n.kind === 'status' ? (n.status
                          ? <><span>{t('notifications.status')}</span> <StatusBadge status={n.status} name={n.statusName} kind={n.statusKind} /> <span>{t('notifications.on')}</span> </>
                          : <><span>{t('notifications.response')}</span> <span>{t('notifications.on')}</span> </>
                        ) : <><strong>{n.commentAuthor || t('notifications.someone')}</strong> <span>{t('notifications.commented')}</span> </>}
                        <Link href={`/p/${postParam({ id: n.postId, slug: n.postSlug })}`}
                          onClick={(e) => {
                            if (e.metaKey || e.ctrlKey || e.shiftKey || e.altKey || e.button !== 0) return
                            if (!n.read && unread === 1 && !markRead.isPending) markRead.mutate()
                          }}>
                          {n.postTitle}
                        </Link>
                      </p>
                      {n.kind === 'comment' && n.commentBody && <p className={s.body}><Linkify text={n.commentBody} /></p>}
                      <time className={s.time} dateTime={n.createdAt}>{timeAgo(n.createdAt)}</time>
                    </div>
                    {!n.read && <span className={s.dot} aria-hidden="true" />}
                    {!n.read && <span className="visually-hidden">{t('notifications.unreadLabel')}</span>}
                  </li>
                ))}
              </ul>
            </section>
          ))}
          {hasNextPage && <div className={s.more}><Button variant="secondary" size="sm" loading={isFetchingNextPage} onClick={() => fetchNextPage()}>{t('notifications.loadMore')}</Button></div>}
        </div>
      )}
    </div>
  )
}
