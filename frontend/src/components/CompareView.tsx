import { useState } from 'react'
import { useInsights } from '../hooks/useInsights'
import type { WatchlistState } from '../hooks/useWatchlist'
import { palette, toneClass, type Convention } from '../lib/colors'
import { COLUMNS, nextSort, sortSymbols, type Column, type Sort } from '../lib/compare'
import { formatPercent } from '../lib/format'
import type { StreamState } from '../lib/quoteStream'
import { regionOf, type Insight, type Quote, type Symbol } from '../types/stock'
import { QuotePrice } from './QuotePrice'
import { RemoveButton } from './RemoveButton'
import { StaleDot } from './StaleDot'
import { WatchlistControls } from './WatchlistControls'

// Metrics come from daily bars, which the server caches for 30 minutes.
const REFRESH_SECONDS = 1800

interface Props {
  watchlist: WatchlistState
  stream: StreamState
  convention: Convention
  onOpen(sym: Symbol): void
}

/** Sortable table of return, trend and risk metrics for the watchlist. */
export function CompareView({ watchlist, stream, convention, onOpen }: Props) {
  const { symbols, remove } = watchlist
  const { insights, errors, error, loading } = useInsights(
    symbols,
    stream.asOf && Math.floor(stream.asOf / REFRESH_SECONDS),
  )
  const [sort, setSort] = useState<Sort | null>(null)
  // Errors for symbols outside the list are failed benchmark indices.
  const failedIndices = Object.keys(errors).filter((sym) => !symbols.includes(sym))

  return (
    <div className="flex flex-col gap-4">
      <div className="w-full sm:w-96">
        <WatchlistControls watchlist={watchlist} />
      </div>
      {error && (
        <p role="alert" className="text-sm text-rose-400">
          Could not load metrics: {error}
        </p>
      )}
      {failedIndices.length > 0 && (
        <p className="text-sm text-amber-400">Index comparison unavailable: no data for {failedIndices.join(', ')}.</p>
      )}
      {symbols.length === 0 ? (
        <p className="py-6 text-center text-sm text-slate-500">Watchlist is empty. Search to add symbols.</p>
      ) : (
        <div className="overflow-x-auto rounded-md border border-slate-800">
          <table className="w-full text-sm whitespace-nowrap tabular-nums" aria-busy={loading}>
            <thead className="border-b border-slate-800 text-xs text-slate-400">
              <tr>
                <th scope="col" className="sticky left-0 bg-slate-950 px-3 py-2 text-left font-medium">
                  Symbol
                </th>
                <th scope="col" className="px-3 py-2 text-right font-medium">
                  Price
                </th>
                {COLUMNS.map((c) => (
                  <HeaderCell key={c.key} column={c} sort={sort} onSort={() => setSort(nextSort(sort, c))} />
                ))}
                <th scope="col">
                  <span className="sr-only">Remove</span>
                </th>
              </tr>
            </thead>
            <tbody className="divide-y divide-slate-800">
              {sortSymbols(symbols, insights, sort).map((sym) => (
                <Row
                  key={sym}
                  sym={sym}
                  quote={stream.quotes[sym]}
                  insight={insights[sym]}
                  error={errors[sym] ?? stream.errors[sym]}
                  loading={loading}
                  convention={convention}
                  onOpen={onOpen}
                  onRemove={remove}
                />
              ))}
            </tbody>
          </table>
        </div>
      )}
      <p className="text-xs text-slate-500">
        Based on daily prices, up to 30 minutes old. “—” means not enough history or no index to compare with. Hover a
        column title for its definition. Past performance does not predict future returns.
      </p>
    </div>
  )
}

function HeaderCell({ column, sort, onSort }: { column: Column; sort: Sort | null; onSort(): void }) {
  const dir = sort?.key === column.key ? sort.dir : null
  return (
    <th
      scope="col"
      aria-sort={dir === null ? undefined : dir === 'asc' ? 'ascending' : 'descending'}
      className="px-1 py-1 text-right font-medium"
    >
      <button
        type="button"
        title={column.help}
        onClick={onSort}
        className={`rounded px-2 py-1 hover:text-slate-100 focus:outline-none focus-visible:ring-2 focus-visible:ring-sky-500 ${
          dir ? 'text-slate-100' : ''
        }`}
      >
        {column.label}
        <span aria-hidden="true" className="ml-1 inline-block w-2">
          {dir === 'asc' ? '↑' : dir === 'desc' ? '↓' : ''}
        </span>
      </button>
    </th>
  )
}

interface RowProps {
  sym: Symbol
  quote: Quote | undefined
  insight: Insight | undefined
  error: string | undefined
  loading: boolean
  convention: Convention
  onOpen(sym: Symbol): void
  onRemove(sym: Symbol): void
}

function Row({ sym, quote, insight, error, loading, convention, onOpen, onRemove }: RowProps) {
  const colors = palette(convention, regionOf(sym))
  return (
    <tr className="group hover:bg-slate-900">
      <th scope="row" className="sticky left-0 bg-slate-950 px-3 py-2 text-left font-normal group-hover:bg-slate-900">
        <button
          type="button"
          onClick={() => onOpen(sym)}
          title={`Open ${sym} in Detail`}
          className="block max-w-48 rounded text-left focus:outline-none focus-visible:ring-2 focus-visible:ring-sky-500"
        >
          <span className="flex items-center gap-1.5 font-mono font-medium">
            {sym}
            {(quote?.stale || insight?.stale) && <StaleDot />}
          </span>
          <span className="block truncate text-xs text-slate-400">
            {error ? <span className="text-rose-400">{error}</span> : (quote?.name ?? ' ')}
          </span>
          {insight && !insight.adjusted && (
            <span className="block text-xs text-amber-400">returns exclude dividends</span>
          )}
        </button>
      </th>
      <td className="px-3 py-2 text-right">
        {quote ? <QuotePrice quote={quote} convention={convention} size="sm" /> : '—'}
      </td>
      {COLUMNS.map((c) => {
        const v = insight?.[c.key] ?? null
        return (
          <td key={c.key} className={`px-3 py-2 text-right ${c.signed && v !== null ? toneClass(colors, v) : ''}`}>
            {v !== null ? (
              c.key === 'volatility' ? `${v.toFixed(2)}%` : formatPercent(v)
            ) : !insight && loading ? (
              <span className="inline-block h-3.5 w-12 animate-pulse rounded bg-slate-800 align-middle" />
            ) : (
              <span className="text-slate-500">—</span>
            )}
          </td>
        )
      })}
      <td className="pr-1">
        <RemoveButton symbol={sym} onRemove={onRemove} />
      </td>
    </tr>
  )
}
