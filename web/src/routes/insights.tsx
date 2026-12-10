import { useSuspenseQuery } from '@tanstack/react-query'
import { useState } from 'react'
import { Link, Redirect } from 'wouter'
import { insightsQuery, meQuery } from '../api/queries'
import type { InsightCounts, Post } from '../api/types'
import { AdminTabs } from '../components/AdminTabs'
import { EmptyState } from '../components/EmptyState'
import { ArrowLeftIcon } from '../components/Icons'
import { StatusBadge } from '../components/StatusBadge'
import { postParam, timeAgo } from '../components/text'
import { getLang, useT, type MessageKey } from '../i18n'
import { buildUrl, useDocumentTitle } from '../router'
import s from './insights.module.css'

export function InsightsPage() {
  const t = useT()
  const { data: me } = useSuspenseQuery(meQuery)
  useDocumentTitle(t('insights.pageTitle'))
  if (!me.user) return <Redirect to={buildUrl('/signin', { redirect: window.location.pathname + window.location.search })} replace />
  if (!me.user.isAdmin) {
    return (
      <>
        <h1 className="visually-hidden">{t('insights.pageTitle')}</h1>
        <EmptyState title={t('error.forbidden')} body={t('triage.forbiddenBody')} action={
          <Link href="/" className="back"><ArrowLeftIcon size={14} /><span>{t('common.allIdeas')}</span></Link>
        } />
      </>
    )
  }
  return <Insights />
}

const TILES: Array<{ key: keyof InsightCounts; label: MessageKey }> = [
  { key: 'ideas', label: 'insights.ideas' }, { key: 'votes', label: 'insights.votes' },
  { key: 'comments', label: 'insights.comments' }, { key: 'members', label: 'insights.members' },
]

function Insights() {
  const t = useT()
  const { data } = useSuspenseQuery(insightsQuery)
  const locale = getLang() === 'vi' ? 'vi-VN' : 'en-US'
  const weeks = data.weekStarts.map((iso) => new Date(iso).toLocaleDateString(locale, { month: 'short', day: 'numeric' }))
  return (
    <div className={`${s.page} wide`}>
      <AdminTabs />
      <header className="page-head"><h1>{t('insights.pageTitle')}</h1><p className="lead">{t('insights.lede')}</p></header>
      <section className={s.tiles} aria-label={t('insights.periodLabel')}>
        {TILES.map((tile) => <Tile key={tile.key} label={t(tile.label)} value={data.current[tile.key]} previous={data.previous[tile.key]} />)}
      </section>
      <div className={s.charts}>
        <BarChart title={t('insights.weeklyVotes')} labels={weeks} values={data.weeklyVotes} unit="insights.nVotes" one="insights.oneVote" />
        <BarChart title={t('insights.weeklyIdeas')} labels={weeks} values={data.weeklyIdeas} unit="insights.nIdeas" one="insights.oneIdea" />
      </div>
      <section className={s.speedBlock}>
        <h2 className={s.listTitle}>{t('insights.speedTitle')}</h2>
        <div className={s.speed}>
          <SpeedTile label={t('insights.responseMedian')} hours={data.responseMedianHours} samples={data.responseSamples} />
          <SpeedTile label={t('insights.shipMedian')} hours={data.shipMedianDays * 24} samples={data.shipSamples} />
        </div>
        <p className={s.speedNote}>{t('insights.speedNote')}</p>
      </section>
      <div className={s.lists}>
        <IdeaList title={t('insights.topOpen')} empty={t('insights.topOpenEmpty')} posts={data.topOpen ?? []}
          meta={(p) => t(p.votes === 1 ? 'insights.oneVote' : 'insights.nVotes', { n: p.votes })} />
        <IdeaList title={t('insights.waiting')} empty={t('insights.waitingEmpty')} posts={data.waiting ?? []}
          meta={(p) => t('insights.posted', { when: timeAgo(p.createdAt) })} />
      </div>
    </div>
  )
}

function Tile({ label, value, previous }: { label: string; value: number; previous: number }) {
  const t = useT()
  const diff = value - previous
  const change = previous === 0
    ? (value === 0 ? t('insights.noChange') : t('insights.newThisPeriod'))
    : diff === 0 ? t('insights.noChange') : t(diff > 0 ? 'insights.up' : 'insights.down', { pct: Math.round((Math.abs(diff) / previous) * 100) })
  return (
    <div className={s.tile}>
      <div className={s.tileLabel}>{label}</div>
      <div className={s.tileValue}>{value.toLocaleString()}</div>
      <div className={s.tileChange}>{diff !== 0 && previous !== 0 && <span aria-hidden className={s.arrow}>{diff > 0 ? '↑' : '↓'}</span>}{change}</div>
    </div>
  )
}

export function SpeedTile({ label, hours, samples }: { label: string; hours: number; samples: number }) {
  const t = useT()
  const value = samples === 0 || !Number.isFinite(hours)
    ? '—'
    : hours < 1
      ? t('insights.underHour')
      : hours < 24
        ? t('insights.hours', { n: Math.round(hours) })
        : t('insights.days', { n: Math.round(hours / 24) })
  const sample = samples === 1 ? t('insights.sampleOne') : t('insights.samples', { n: samples })
  return (
    <div className={s.tile}>
      <div className={s.tileLabel}>{label}</div>
      <div className={s.tileValue}>{value}</div>
      <div className={s.tileChange}>{samples === 0 ? t('insights.noHistory') : sample}</div>
    </div>
  )
}

const W = 480, H = 160, PAD_TOP = 8, PAD_BOTTOM = 26, PAD_LEFT = 48
const axisLabel = (v: number) => (v >= 1000 ? `${Number((v / 1000).toFixed(1))}k` : String(v))

function BarChart({ title, labels, values, unit, one }: { title: string; labels: string[]; values: number[]; unit: MessageKey; one: MessageKey }) {
  const t = useT()
  const [hover, setHover] = useState<number | null>(null)
  const top = niceMax(Math.max(1, ...values)), plotW = W - PAD_LEFT, plotH = H - PAD_TOP - PAD_BOTTOM
  const slot = plotW / values.length, barW = Math.max(4, slot - 2), total = values.reduce((a, b) => a + b, 0)
  const y = (v: number) => PAD_TOP + plotH - (v / top) * plotH
  return (
    <figure className={s.chart}>
      <figcaption className={s.chartHead}>
        <span className={s.chartTitle}>{title}</span>
        <span className={s.chartTotal}>{t('insights.twelveWeeks', { n: total.toLocaleString() })}</span>
      </figcaption>
      <div className={s.plot}>
        <svg viewBox={`0 0 ${W} ${H}`} className={s.svg} onMouseLeave={() => setHover(null)}>
          {[0, top / 2, top].map((v) => (
            <g key={v}>
              <line x1={PAD_LEFT} x2={W} y1={y(v)} y2={y(v)} className={v === 0 ? s.baseline : s.grid} />
              <text x={PAD_LEFT - 6} y={y(v)} className={s.axis} textAnchor="end" dominantBaseline="middle">{axisLabel(v)}</text>
            </g>
          ))}
          {values.map((v, i) => {
            const x = PAD_LEFT + i * slot + 1
            const valueLabel = t(v === 1 ? one : unit, { n: v })
            return (
              <g key={i}>
                {v > 0 && <path d={barPath(x, y(0), barW, (v / top) * plotH)} className={hover === i ? s.barHover : s.bar} />}
                <rect x={PAD_LEFT + i * slot} y={PAD_TOP} width={slot} height={plotH} className={s.hit} tabIndex={0} role="img"
                  aria-label={`${t('insights.weekOf', { date: labels[i] ?? '' })}: ${valueLabel}`}
                  onMouseEnter={() => setHover(i)} onFocus={() => setHover(i)} onBlur={() => setHover(null)}
                  onClick={() => setHover((current) => (current === i ? null : i))} />
                {(i % 3 === 0 || i === values.length - 1) && <text x={x + barW / 2} y={H - 6} className={s.axis} textAnchor="middle">{labels[i]}</text>}
              </g>
            )
          })}
        </svg>
        {hover !== null && values[hover] !== undefined && (
          <div className={s.tooltip} style={{ left: `${((PAD_LEFT + hover * slot + slot / 2) / W) * 100}%`, top: `${(y(values[hover] ?? 0) / H) * 100}%` }}>
            <div className={s.tooltipLabel}>{t('insights.weekOf', { date: labels[hover] ?? '' })}</div>
            <div className={s.tooltipValue}>{t(values[hover] === 1 ? one : unit, { n: values[hover] ?? 0 })}</div>
          </div>
        )}
      </div>
      <table className="visually-hidden">
        <caption>{title}</caption>
        <thead><tr><th scope="col">{t('insights.week')}</th><th scope="col">{title}</th></tr></thead>
        <tbody>{values.map((v, i) => <tr key={i}><th scope="row">{labels[i]}</th><td>{v}</td></tr>)}</tbody>
      </table>
    </figure>
  )
}

export function niceMax(max: number): number {
  if (max <= 4) return 4
  const pow = 10 ** Math.floor(Math.log10(max))
  for (const step of [1, 2, 4, 5, 6, 8, 10]) { const top = step * pow; if (top >= max && top % 2 === 0) return top }
  return 10 * pow
}

function barPath(x: number, base: number, w: number, h: number): string {
  const r = Math.min(4, w / 2, h), top = base - h
  return `M${x},${base}V${top + r}Q${x},${top} ${x + r},${top}H${x + w - r}Q${x + w},${top} ${x + w},${top + r}V${base}Z`
}

function IdeaList({ title, empty, posts, meta }: { title: string; empty: string; posts: Post[]; meta: (p: Post) => string }) {
  return (
    <section className={s.list}>
      <h2 className={s.listTitle}>{title}</h2>
      {posts.length === 0 ? <p className={s.listEmpty}>{empty}</p> : (
        <ol className={s.items}>
          {posts.map((p) => (
            <li key={p.id}>
              <Link href={`/p/${postParam(p)}`} className={s.item}>
                <span className={s.itemTitle}>{p.title}</span>
                <span className={s.itemMeta}><StatusBadge status={p.status} name={p.statusName} kind={p.statusKind} /><span>{meta(p)}</span></span>
              </Link>
            </li>
          ))}
        </ol>
      )}
    </section>
  )
}
