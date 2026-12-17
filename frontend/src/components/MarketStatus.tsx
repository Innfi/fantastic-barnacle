import { useNow } from '../hooks/useNow'
import { formatDuration, formatMarketTime } from '../lib/time'
import type { MarketSnapshot, Region } from '../types/stock'

const NAMES: Record<Region, string> = { US: 'US', KR: 'KRX' }

/** Open/closed badges per market, from the stream's `market` event (the backend owns market hours). */
export function MarketStatus({ market }: { market: MarketSnapshot | null }) {
  const now = useNow(30_000)
  if (!market) return null
  return (
    <div className="flex gap-2 text-xs">
      {(['US', 'KR'] as const).map((region) => {
        const st = market[region]
        if (!st) return null
        const next = st.open ? st.nextClose : st.nextOpen
        const left = next ? next - now : null
        const when = left === null ? '' : left > 0 ? ` · ${st.open ? 'closes' : 'opens'} in ${formatDuration(left)}` : ''
        return (
          <span
            key={region}
            title={next ? `${st.open ? 'Closes' : 'Opens'} ${formatMarketTime(next, region)}` : undefined}
            className={`flex items-center gap-1.5 rounded-full border px-2 py-0.5 ${
              st.open ? 'border-emerald-800 text-emerald-300' : 'border-slate-700 text-slate-400'
            }`}
          >
            <span className={`inline-block size-1.5 rounded-full ${st.open ? 'bg-emerald-400' : 'bg-slate-500'}`} />
            {NAMES[region]} {st.open ? 'open' : 'closed'}
            <span className="text-slate-500">{when}</span>
          </span>
        )
      })}
    </div>
  )
}
