import { palette, toneClass, type Convention } from '../lib/colors'
import { formatChange, formatPercent, formatPrice } from '../lib/format'
import { displayCurrency, regionOf, type Quote, type Symbol } from '../types/stock'

interface Props {
  symbols: readonly Symbol[]
  quotes: Record<Symbol, Quote>
  errors: Record<Symbol, string>
  selected: Symbol | null
  onSelect(sym: Symbol): void
  onRemove(sym: Symbol): void
  convention: Convention
}

export function Watchlist({ symbols, quotes, errors, selected, onSelect, onRemove, convention }: Props) {
  if (symbols.length === 0) {
    return <p className="px-3 py-6 text-center text-sm text-slate-500">Watchlist is empty. Search to add symbols.</p>
  }
  return (
    <ul className="divide-y divide-slate-800" aria-label="Watchlist">
      {symbols.map((sym) => (
        <Row
          key={sym}
          sym={sym}
          quote={quotes[sym]}
          error={errors[sym]}
          selected={sym === selected}
          onSelect={onSelect}
          onRemove={onRemove}
          convention={convention}
        />
      ))}
    </ul>
  )
}

interface RowProps {
  sym: Symbol
  quote: Quote | undefined
  error: string | undefined
  selected: boolean
  onSelect(sym: Symbol): void
  onRemove(sym: Symbol): void
  convention: Convention
}

function Row({ sym, quote, error, selected, onSelect, onRemove, convention }: RowProps) {
  const tone = quote ? toneClass(palette(convention, regionOf(sym)), quote.change) : 'text-slate-400'
  const cur = quote ? displayCurrency(sym, quote.currency) : ''
  return (
    <li className={`group relative flex items-center ${selected ? 'bg-slate-800/70' : 'hover:bg-slate-900'}`}>
      <button
        type="button"
        onClick={() => onSelect(sym)}
        aria-current={selected || undefined}
        className="flex min-w-0 flex-1 items-center gap-3 px-3 py-2 text-left focus:outline-none focus-visible:ring-2 focus-visible:ring-sky-500 focus-visible:ring-inset"
      >
        <div className="min-w-0 flex-1">
          <div className="flex items-center gap-1.5 font-mono text-sm font-medium">
            {sym}
            {quote?.stale && (
              <span
                title="Data source unavailable; showing the last cached quote"
                className="inline-block size-1.5 rounded-full bg-amber-400"
                aria-label="stale"
              />
            )}
          </div>
          <div className="truncate text-xs text-slate-400">
            {error ? <span className="text-rose-400">{error}</span> : (quote?.name ?? ' ')}
          </div>
        </div>
        <div className="text-right tabular-nums">
          {quote ? (
            <>
              <div className="text-sm">{formatPrice(quote.price, cur)}</div>
              <div className={`text-xs ${tone}`}>
                {formatChange(quote.change, cur)} ({formatPercent(quote.changePercent)})
              </div>
            </>
          ) : error ? (
            <div className="text-sm text-slate-500">—</div>
          ) : (
            <div aria-label="loading" className="space-y-1">
              <div className="ml-auto h-3.5 w-16 animate-pulse rounded bg-slate-800" />
              <div className="ml-auto h-3 w-20 animate-pulse rounded bg-slate-800" />
            </div>
          )}
        </div>
      </button>
      <button
        type="button"
        onClick={() => onRemove(sym)}
        aria-label={`Remove ${sym}`}
        title={`Remove ${sym}`}
        className="mr-1 rounded px-2 py-1 text-slate-500 opacity-0 group-hover:opacity-100 hover:text-rose-400 focus:opacity-100 focus:outline-none focus-visible:ring-2 focus-visible:ring-sky-500"
      >
        ×
      </button>
    </li>
  )
}
