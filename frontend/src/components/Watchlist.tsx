import type { Convention } from '../lib/colors'
import type { Quote, Symbol } from '../types/stock'
import { QuotePrice } from './QuotePrice'
import { RemoveButton } from './RemoveButton'
import { StaleDot } from './StaleDot'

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
            {quote?.stale && <StaleDot />}
          </div>
          <div className="truncate text-xs text-slate-400">
            {error ? <span className="text-rose-400">{error}</span> : (quote?.name ?? ' ')}
          </div>
        </div>
        <div>
          {quote ? (
            <QuotePrice quote={quote} convention={convention} size="sm" />
          ) : error ? (
            <div className="text-right text-sm text-slate-500">—</div>
          ) : (
            <div aria-label="loading" className="space-y-1">
              <div className="ml-auto h-3.5 w-16 animate-pulse rounded bg-slate-800" />
              <div className="ml-auto h-3 w-20 animate-pulse rounded bg-slate-800" />
            </div>
          )}
        </div>
      </button>
      <div className="mr-1">
        <RemoveButton symbol={sym} onRemove={onRemove} />
      </div>
    </li>
  )
}
