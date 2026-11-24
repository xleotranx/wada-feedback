import { Link } from 'wouter'
import { buttonClass } from '../components/Button'
import { useSearchParams } from '../router'

export function CheckInbox() {
  const { email } = useSearchParams()
  return (
    <div className="narrow">
      <header className="page-head">
        <h1>Check your inbox</h1>
        <p className="lead">
          We sent a sign-in link to <strong>{email || 'your email'}</strong>. Click it and you&apos;re in.
        </p>
      </header>
      <p className="muted small">The link expires in 15 minutes. If you don&apos;t see it, check your spam folder.</p>
      <div className="error-note">
        <Link href="/signin" className={buttonClass('secondary')}>
          Use a different email
        </Link>
      </div>
    </div>
  )
}
