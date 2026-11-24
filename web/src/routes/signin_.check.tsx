import { Link } from 'wouter'
import { buttonClass } from '../components/Button'
import { ArrowLeftIcon, MailIcon } from '../components/Icons'
import { useT } from '../i18n'
import { buildUrl, useDocumentTitle, useSearchParams } from '../router'
import s from './auth.module.css'

export function CheckInbox() {
  const t = useT()
  const { email } = useSearchParams()
  useDocumentTitle(t('check.pageTitle'))
  return (
    <div className={s.shell}>
      <Link href="/" className="back">
        <ArrowLeftIcon size={15} />
        <span>{t('common.allIdeas')}</span>
      </Link>

      <div className={s.card}>
        <div className={s.emblem} aria-hidden="true">
          <MailIcon size={19} />
        </div>
        <header className={s.head}>
          <h1 className={s.title}>{t('check.pageTitle')}</h1>
          <p className="lead">
            {t('check.leadPrefix')} <strong>{email || t('check.yourEmail')}</strong>
            {t('check.leadSuffix')}
          </p>
        </header>
        <p className={s.note}>{t('check.note')}</p>
        <div className={s.actions}>
          <Link href={buildUrl('/signin', { email })} className={buttonClass('secondary', true)}>
            {t('check.otherEmail')}
          </Link>
        </div>
      </div>
    </div>
  )
}
