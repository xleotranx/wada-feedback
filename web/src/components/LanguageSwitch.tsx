import { useQuery } from '@tanstack/react-query'
import { Fragment, type KeyboardEvent } from 'react'
import { meQuery, useUpdateMe } from '../api/queries'
import { LANGS, setLang, useLang, useT, type Lang } from '../i18n'
import { toast } from './Toast'
import s from './LanguageSwitch.module.css'

const LABEL: Record<Lang, string> = { en: 'English', vi: 'Tiếng Việt' }
const SHORT: Record<Lang, string> = { en: 'EN', vi: 'VI' }

export function LanguageSwitch({ compact = false }: { compact?: boolean }) {
  const t = useT(), current = useLang(), { data: me } = useQuery(meQuery), update = useUpdateMe()
  const choose = (next: Lang) => {
    if (next === current) return
    setLang(next)
    if (me?.user) update.mutate({ lang: next }, { onError: (e) => toast.error(e.message) })
  }
  const onKeyDown = (e: KeyboardEvent<HTMLDivElement>) => {
    const step = e.key === 'ArrowLeft' || e.key === 'ArrowUp' ? -1 : e.key === 'ArrowRight' || e.key === 'ArrowDown' ? 1 : 0
    if (!step) return
    e.preventDefault()
    const next = LANGS[(LANGS.indexOf(current) + step + LANGS.length) % LANGS.length]!
    const group = e.currentTarget
    choose(next)
    requestAnimationFrame(() => group.querySelector<HTMLElement>(`[lang="${next}"]`)?.focus())
  }
  return (
    <div className={`${s.group} ${compact ? s.compact : ''}`} role="radiogroup" aria-label={t('settings.language')} onKeyDown={onKeyDown}>
      {LANGS.map((l, i) => (
        <Fragment key={l}>
          {compact && i > 0 && <span className={s.divider} aria-hidden="true">/</span>}
          <button type="button" role="radio" aria-checked={current === l} aria-label={LABEL[l]} lang={l} title={LABEL[l]}
            tabIndex={current === l ? 0 : -1} className={`${s.option} ${current === l ? s.active : ''}`} onClick={() => choose(l)}>
            {compact ? SHORT[l] : LABEL[l]}
          </button>
        </Fragment>
      ))}
    </div>
  )
}
