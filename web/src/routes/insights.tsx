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

  if (!me.user) {
    return (
      <Redirect
        to={buildUrl('/signin', { redirect: window.location.pathname + window.location.search })}
        replace
      />
    )
  }
  if (!me.user.isAdmin) {
    return (
      <>
        <h1 className="visually-hidden">{t('insights.pageTitle')}</h1>
        <EmptyState
          title={t('error.forbidden')}
          body={t('triage.forbiddenBody')}
          action={
            <Link href="/" className="back">
              <ArrowLeftIcon size={14} />
              <span>{t('common.allIdeas')}</span>
            </Link>
          }
        />
      </>
    )
  }
  return <Insights />
}

const TILES: Array<{ key: keyof InsightCounts; label: MessageKey }> = [
  { key: 'ideas', label: 'insights.ideas' },
  { key: 'votes', label: 'insights.votes' },
  { key: 'comments', label: 'insights.comments' },
  { key: 'members', label: 'insights.members' },
]

function Insights() {
  const t = useT()
  const { data } = useSuspenseQuery(insightsQuery)
  const weeks = data.weekStarts.map(weekLabel)

  return (
    <div className={`${s.page} wide`}>
      <AdminTabs />

      <header className="page-head">
        <h1>{t('insights.pageTitle')}</h1>
        <p className="lead">{t('insights.lede')}</p>
      </header>

      <section className={s.tiles} aria-label={t('insights.periodLabel')}>
        {TILES.map((tile) => (
          <Tile
            key={tile.key}
            label={t(tile.label)}
            value={data.current[tile.key]}
            previous={data.previous[tile.key]}
          />
        ))}
      </section>

      <div className={s.charts}>
        <BarChart title={t('insights.weeklyVotes')} labels={weeks} values={data.weeklyVotes} unit="insights.nVotes" one="insights.oneVote" />
        <BarChart title={t('insights.weeklyIdeas')} labels={weeks} values={data.weeklyIdeas} unit="insights.nIdeas" one="insights.oneIdea" />
      </div>

      <div className={s.lists}>
        <IdeaList
          title={t('insights.topOpen')}
          empty={t('insights.topOpenEmpty')}
          posts={data.topOpen ?? []}
          meta={(p) => t(p.votes === 1 ? 'insights.oneVote' : 'insights.nVotes', { n: p.votes })}
        />
        <IdeaList
          title={t('insights.waiting')}
          empty={t('insights.waitingEmpty')}
          posts={data.waiting ?? []}
          meta={(p) => t('insights.posted', { when: timeAgo(p.createdAt) })}
        />
      </div>
    </div>
  )
}

function weekLabel(iso: string): string {
  const locale = getLang() === 'vi' ? 'vi-VN' : 'en-US'
  return new Date(iso).toLocaleDateString(locale, { month: 'short', day: 'numeric' })
}

function Tile({ label, value, previous }: { label: string; value: number; previous: number }) {
  const t = useT()
  const diff = value - previous
  let change: string
  if (previous === 0) change = value === 0 ? t('insights.noChange') : t('insights.newThisPeriod')
  else if (diff === 0) change = t('insights.noChange')
  else {
    const pct = Math.round((Math.abs(diff) / previous) * 100)
    change = t(diff > 0 ? 'insights.up' : 'insights.down', { pct })
  }
  return (
    <div className={s.tile}>
      <div className={s.tileLabel}>{label}</div>
      <div className={s.tileValue}>{value.toLocaleString()}</div>
      <div className={s.tileChange}>
        {diff !== 0 && previous !== 0 && (
          <span aria-hidden className={s.arrow}>
            {diff > 0 ? '↑' : '↓'}
          </span>
        )}
        {change}
      </div>
    </div>
  )
}

const W = 480
const H = 160
const PAD_TOP = 8
const PAD_BOTTOM = 22
const PAD_LEFT = 28

/** A single-series weekly bar chart, with a tooltip per bar and a table for screen readers. */
function BarChart({
  title,
  labels,
  values,
  unit,
  one,
}: {
  title: string
  labels: string[]
  values: number[]
  unit: MessageKey
  one: MessageKey
}) {
  const t = useT()
  const [hover, setHover] = useState<number | null>(null)
  const max = Math.max(1, ...values)
  const top = niceMax(max)
  const plotW = W - PAD_LEFT
  const plotH = H - PAD_TOP - PAD_BOTTOM
  const slot = plotW / values.length
  const barW = Math.max(4, slot - 2)
  const total = values.reduce((a, b) => a + b, 0)
  const y = (v: number) => PAD_TOP + plotH - (v / top) * plotH

  return (
    <figure className={s.chart}>
      <figcaption className={s.chartHead}>
        <span className={s.chartTitle}>{title}</span>
        <span className={s.chartTotal}>{t('insights.twelveWeeks', { n: total.toLocaleString() })}</span>
      </figcaption>
      <div className={s.plot}>
        <svg viewBox={`0 0 ${W} ${H}`} className={s.svg} aria-hidden onMouseLeave={() => setHover(null)}>
          {[0, top / 2, top].map((v) => (
            <g key={v}>
              <line x1={PAD_LEFT} x2={W} y1={y(v)} y2={y(v)} className={v === 0 ? s.baseline : s.grid} />
              <text x={PAD_LEFT - 6} y={y(v)} className={s.axis} textAnchor="end" dominantBaseline="middle">
                {v}
              </text>
            </g>
          ))}
          {values.map((v, i) => {
            const x = PAD_LEFT + i * slot + 1
            const h = (v / top) * plotH
            return (
              <g key={i}>
                {v > 0 && <path d={barPath(x, y(0), barW, h)} className={hover === i ? s.barHover : s.bar} />}
                <rect
                  x={PAD_LEFT + i * slot}
                  y={PAD_TOP}
                  width={slot}
                  height={plotH}
                  className={s.hit}
                  onMouseEnter={() => setHover(i)}
                />
                {(i % 3 === 0 || i === values.length - 1) && (
                  <text x={x + barW / 2} y={H - 6} className={s.axis} textAnchor="middle">
                    {labels[i]}
                  </text>
                )}
              </g>
            )
          })}
        </svg>
        {hover !== null && values[hover] !== undefined && (
          <div
            className={s.tooltip}
            style={{
              left: `${((PAD_LEFT + hover * slot + slot / 2) / W) * 100}%`,
              top: `${(y(values[hover] ?? 0) / H) * 100}%`,
            }}
          >
            <div className={s.tooltipLabel}>{t('insights.weekOf', { date: labels[hover] ?? '' })}</div>
            <div className={s.tooltipValue}>{t(values[hover] === 1 ? one : unit, { n: values[hover] ?? 0 })}</div>
          </div>
        )}
      </div>
      <table className="visually-hidden">
        <caption>{title}</caption>
        <thead>
          <tr>
            <th scope="col">{t('insights.week')}</th>
            <th scope="col">{title}</th>
          </tr>
        </thead>
        <tbody>
          {values.map((v, i) => (
            <tr key={i}>
              <th scope="row">{labels[i]}</th>
              <td>{v}</td>
            </tr>
          ))}
        </tbody>
      </table>
    </figure>
  )
}

/** A round number at or above max, so the top gridline reads cleanly. */
export function niceMax(max: number): number {
  if (max <= 4) return 4
  const pow = 10 ** Math.floor(Math.log10(max))
  for (const step of [1, 2, 4, 5, 6, 8, 10]) {
    const top = step * pow
    if (top >= max && top % 2 === 0) return top
  }
  return 10 * pow
}

/** A bar anchored to the baseline with 4px rounded top corners. */
function barPath(x: number, base: number, w: number, h: number): string {
  const r = Math.min(4, w / 2, h)
  const top = base - h
  return `M${x},${base}V${top + r}Q${x},${top} ${x + r},${top}H${x + w - r}Q${x + w},${top} ${x + w},${top + r}V${base}Z`
}

function IdeaList({
  title,
  empty,
  posts,
  meta,
}: {
  title: string
  empty: string
  posts: Post[]
  meta: (p: Post) => string
}) {
  return (
    <section className={s.list}>
      <h2 className={s.listTitle}>{title}</h2>
      {posts.length === 0 ? (
        <p className={s.listEmpty}>{empty}</p>
      ) : (
        <ol className={s.items}>
          {posts.map((p) => (
            <li key={p.id}>
              <Link href={`/p/${postParam(p)}`} className={s.item}>
                <span className={s.itemTitle}>{p.title}</span>
                <span className={s.itemMeta}>
                  <StatusBadge status={p.status} name={p.statusName} kind={p.statusKind} />
                  <span>{meta(p)}</span>
                </span>
              </Link>
            </li>
          ))}
        </ol>
      )}
    </section>
  )
}
