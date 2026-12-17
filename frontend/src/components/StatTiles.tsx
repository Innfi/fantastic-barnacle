import type { ReactNode } from 'react'
import { formatAmount, formatVolume } from '../lib/format'
import type { Stats } from '../lib/stats'

interface Props {
  stats: Stats | null // null while the quote loads
  currency: string
  price: number | null
}

/** Open, day range, prev close, volume, 52-week range with the price's position in it. */
export function StatTiles({ stats, currency, price }: Props) {
  const amt = (v: number | null) => (v === null || v <= 0 ? '—' : formatAmount(v, currency))
  const range = (lo: number | null, hi: number | null) => (lo && hi ? `${amt(lo)} – ${amt(hi)}` : '—')
  const tiles: { label: string; value: string | null; extra?: ReactNode }[] = [
    { label: 'Open', value: stats && amt(stats.open) },
    { label: 'Prev close', value: stats && amt(stats.prevClose) },
    { label: 'Day range', value: stats && range(stats.dayLow, stats.dayHigh) },
    { label: 'Volume', value: stats && (stats.volume > 0 ? formatVolume(stats.volume) : '—') },
    {
      label: '52W range',
      value: stats && range(stats.low52, stats.high52),
      extra: stats && <RangeBar lo={stats.low52} hi={stats.high52} at={price} />,
    },
  ]
  return (
    <dl className="grid grid-cols-2 gap-2 sm:grid-cols-3 lg:grid-cols-5">
      {tiles.map((t) => (
        <div key={t.label} className="rounded-md border border-slate-800 px-3 py-2">
          <dt className="text-xs text-slate-500">{t.label}</dt>
          <dd className="mt-0.5 text-sm tabular-nums">
            {t.value ?? <span className="inline-block h-4 w-20 animate-pulse rounded bg-slate-800 align-middle" />}
          </dd>
          {t.extra}
        </div>
      ))}
    </dl>
  )
}

function RangeBar({ lo, hi, at }: { lo: number | null; hi: number | null; at: number | null }) {
  if (lo === null || hi === null || at === null || hi <= lo) return null
  const pct = Math.min(100, Math.max(0, ((at - lo) / (hi - lo)) * 100))
  return (
    <div className="relative mt-1.5 h-1 rounded bg-slate-800" aria-label={`${pct.toFixed(0)}% of 52-week range`}>
      <div className="absolute top-1/2 size-2 -translate-x-1/2 -translate-y-1/2 rounded-full bg-sky-400" style={{ left: `${pct}%` }} />
    </div>
  )
}
