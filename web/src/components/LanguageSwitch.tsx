import { useQuery } from '@tanstack/react-query'
import { Fragment } from 'react'
import { meQuery, useUpdateMe } from '../api/queries'
import { LANGS, setLang, useLang, useT, type Lang } from '../i18n'
import { toast } from './Toast'
import s from './LanguageSwitch.module.css'

// Each language is named in itself; these labels are never translated.
const LABEL: Record<Lang, string> = { en: 'English', vi: 'Tiếng Việt' }
const SHORT: Record<Lang, string> = { en: 'EN', vi: 'VI' }

/** Language picker. Signed-in users also store the choice on their account, so emails follow it. */
export function LanguageSwitch({ compact = false }: { compact?: boolean }) {
  const t = useT()
  const current = useLang()
  const { data: me } = useQuery(meQuery)
  const update = useUpdateMe()

  function choose(next: Lang) {
    if (next === current) return
    setLang(next)
    if (me?.user) update.mutate({ lang: next }, { onError: (e) => toast.error(e.message) })
  }

  return (
    <div className={`${s.group} ${compact ? s.compact : ''}`} role="radiogroup" aria-label={t('settings.language')}>
      {LANGS.map((l, i) => (
        <Fragment key={l}>
          {compact && i > 0 && (
            <span className={s.divider} aria-hidden="true">
              /
            </span>
          )}
          <button
            type="button"
            role="radio"
            aria-checked={current === l}
            aria-label={LABEL[l]}
            lang={l}
            title={LABEL[l]}
            className={`${s.option} ${current === l ? s.active : ''}`}
            onClick={() => choose(l)}
          >
            {compact ? SHORT[l] : LABEL[l]}
          </button>
        </Fragment>
      ))}
    </div>
  )
}
