import { Link } from 'wouter'
import { buttonClass } from '../components/Button'
import { ArrowLeftIcon, MailIcon } from '../components/Icons'
import { buildUrl, useDocumentTitle, useSearchParams } from '../router'
import s from './auth.module.css'

export function CheckInbox() {
  const { email } = useSearchParams()
  useDocumentTitle('Check your inbox')
  return (
    <div className={s.shell}>
      <Link href="/" className="back">
        <ArrowLeftIcon size={15} />
        <span>All ideas</span>
      </Link>

      <div className={s.card}>
        <div className={s.emblem} aria-hidden="true">
          <MailIcon size={19} />
        </div>
        <header className={s.head}>
          <h1 className={s.title}>Check your inbox</h1>
          <p className="lead">
            We sent a sign-in link to <strong>{email || 'your email'}</strong>. Click it and you&apos;re in.
          </p>
        </header>
        <p className={s.note}>The link expires in 15 minutes. If you don&apos;t see it, check your spam folder.</p>
        <div className={s.actions}>
          <Link href={buildUrl('/signin', { email })} className={buttonClass('secondary', true)}>
            Use a different email
          </Link>
        </div>
      </div>
    </div>
  )
}
