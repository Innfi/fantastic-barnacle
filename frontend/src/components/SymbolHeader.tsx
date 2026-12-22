import type { ReactNode } from 'react'
import { palette, toneClass, type Convention } from '../lib/colors'
import { formatChange, formatPercent, formatPrice } from '../lib/format'
import { formatMarketTime } from '../lib/time'
import { displayCurrency, isIndex, regionOf, type Quote, type Symbol } from '../types/stock'

interface Props {
  symbol: Symbol
  quote: Quote | undefined
  error: string | undefined
  convention: Convention
}

export function SymbolHeader({ symbol, quote, error, convention }: Props) {
  const region = regionOf(symbol)
  const p = palette(convention, region)
  const cur = quote ? displayCurrency(symbol, quote.currency) : ''
  return (
    <div className="flex items-start justify-between gap-4">
      <div className="min-w-0">
        <div className="flex items-center gap-2">
          <h2 className="font-mono text-xl font-semibold">{symbol}</h2>
          {isIndex(symbol) && (
            <Badge tone="slate" title="Market index; values are points">
              index
            </Badge>
          )}
          {region === 'KR' && (
            <Badge tone="slate" title="Yahoo's Korean quotes can lag the exchange by about 20 minutes">
              delayed ~20m
            </Badge>
          )}
          {quote?.stale && (
            <Badge tone="amber" title="Data source unavailable; showing the last cached quote">
              stale
            </Badge>
          )}
        </div>
        <p className="truncate text-sm text-slate-400">
          {quote ? `${quote.name} · ${quote.exchange}` : error ? <span className="text-rose-400">{error}</span> : ' '}
        </p>
      </div>
      {quote && (
        <div className="text-right tabular-nums">
          <div className="text-2xl">{formatPrice(quote.price, cur)}</div>
          <div className={toneClass(p, quote.change)}>
            {formatChange(quote.change, cur)} ({formatPercent(quote.changePercent)})
          </div>
          {quote.marketTime > 0 && (
            <div className="text-xs text-slate-500">as of {formatMarketTime(quote.marketTime, region)}</div>
          )}
        </div>
      )}
    </div>
  )
}

function Badge({ tone, title, children }: { tone: 'slate' | 'amber'; title: string; children: ReactNode }) {
  const cls = tone === 'amber' ? 'border-amber-800 text-amber-300' : 'border-slate-700 text-slate-400'
  return (
    <span title={title} className={`rounded border px-1.5 py-px text-[0.65rem] tracking-wide uppercase ${cls}`}>
      {children}
    </span>
  )
}
