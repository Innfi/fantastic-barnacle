import { useState } from 'react'
import { useExchangeRate } from '../hooks/useExchangeRate'
import type { PortfolioState } from '../hooks/usePortfolio'
import { palette, toneClass, type Convention } from '../lib/colors'
import { formatAmount, formatChange, formatPercent, formatPrice } from '../lib/format'
import { currencyOf, MAX_HOLDINGS, needsRate, valuate, type Amounts, type Currency, type Holding } from '../lib/portfolio'
import type { StreamState } from '../lib/quoteStream'
import { regionOf, type Quote, type Symbol } from '../types/stock'
import { Button } from './Field'
import { GoalBar } from './GoalBar'
import { HoldingForm } from './HoldingForm'
import { SegmentedToggle } from './SegmentedToggle'
import { StaleDot } from './StaleDot'
import { TickerSearch } from './TickerSearch'

const CURRENCIES: readonly { value: Currency; label: string }[] = [
  { value: 'KRW', label: '₩ KRW' },
  { value: 'USD', label: '$ USD' },
]

interface Props {
  state: PortfolioState
  stream: StreamState
  convention: Convention
}

/** What the user owns: total value, progress to the goal, and each holding. */
export function AssetsView({ state, stream, convention }: Props) {
  const { portfolio, saveHolding, removeHolding, setGoal, setCurrency } = state
  const { holdings, goal, currency } = portfolio
  const [editing, setEditing] = useState<Symbol | null>(null)

  const wantRate = needsRate(portfolio)
  const { fx, error: fxError } = useExchangeRate(wantRate)
  const rate = fx?.rate ?? null
  const { rows, total, excluded } = valuate(portfolio, stream.quotes, rate)

  // Until every quote (and the rate) has arrived or failed, a total would be
  // a wrong number that looks right.
  const streamDown = stream.batchError !== null || stream.connError !== null
  const pending =
    (!streamDown && holdings.some((h) => !stream.quotes[h.symbol] && !stream.errors[h.symbol])) ||
    (wantRate && rate === null && fxError === null)
  const shownTotal = pending ? null : total
  const stale = holdings.some((h) => stream.quotes[h.symbol]?.stale) || (wantRate && fx?.stale)
  const held = holdings.find((h) => h.symbol === editing)

  return (
    <div className="flex flex-col gap-4">
      {holdings.length > 0 && (
        <section aria-label="Total" className="flex flex-col gap-4 rounded-md border border-slate-800 p-4">
          <div className="flex flex-wrap items-start justify-between gap-4">
            <div aria-busy={pending}>
              <h2 className="flex items-center gap-1.5 text-sm text-slate-400">Total value {stale && <StaleDot />}</h2>
              {pending ? (
                <div className="mt-2 h-9 w-56 animate-pulse rounded bg-slate-800" />
              ) : (
                <p className="text-4xl font-semibold tabular-nums">{total ? formatPrice(total.value, currency) : '—'}</p>
              )}
              {shownTotal && (
                <dl className="mt-2 flex flex-wrap gap-x-6 gap-y-1 text-sm">
                  <Delta label="Day change" change={shownTotal.dayChange} percent={shownTotal.dayPercent} currency={currency} convention={convention} />
                  <Delta label="Total gain" change={shownTotal.gain} percent={shownTotal.gainPercent} currency={currency} convention={convention} />
                </dl>
              )}
            </div>
            <SegmentedToggle label="Total currency" options={CURRENCIES} value={currency} onChange={setCurrency} />
          </div>

          {!pending && excluded.length > 0 && (
            <p role="alert" className="text-sm text-amber-400">
              Total leaves out {excluded.join(', ')}: {wantRate && rate === null ? 'exchange rate or price' : 'price'} unavailable.
            </p>
          )}

          <GoalBar goal={goal} value={shownTotal?.value ?? null} currency={currency} rate={rate} onChange={setGoal} />
        </section>
      )}

      {holdings.length === 0 && !editing && (
        <div className="py-8 text-center">
          <h2 className="text-xl font-semibold">See all your US and Korean stocks as one number</h2>
          <p className="mt-2 text-sm text-slate-400">
            Add what you own to follow its total value and your progress to a goal. Saved only in this browser.
          </p>
        </div>
      )}

      {editing ? (
        <HoldingForm
          key={editing}
          symbol={editing}
          holding={held}
          onSave={saveHolding}
          onDelete={removeHolding}
          onClose={() => setEditing(null)}
        />
      ) : (
        <div className={`w-full sm:w-96 ${holdings.length === 0 ? 'mx-auto' : ''}`}>
          <TickerSearch
            tradableOnly
            placeholder="Add a holding: AAPL, apple, 005930"
            onAdd={setEditing}
            has={(sym) => holdings.some((h) => h.symbol === sym)}
            full={holdings.length >= MAX_HOLDINGS}
          />
        </div>
      )}

      {holdings.length > 0 && (
        <>
          <div className="overflow-x-auto rounded-md border border-slate-800">
            <table className="w-full text-sm whitespace-nowrap tabular-nums">
              <thead className="border-b border-slate-800 text-xs text-slate-400">
                <tr>
                  {['Holding', 'Shares', 'Avg cost', 'Price', 'Value', 'Day change', 'Gain'].map((h, i) => (
                    <th key={h} scope="col" className={`px-3 py-2 font-medium ${i === 0 ? 'text-left' : 'text-right'}`}>
                      {h}
                    </th>
                  ))}
                  <th scope="col">
                    <span className="sr-only">Edit</span>
                  </th>
                </tr>
              </thead>
              <tbody className="divide-y divide-slate-800">
                {holdings.map((h) => (
                  <Row
                    key={h.symbol}
                    holding={h}
                    quote={stream.quotes[h.symbol]}
                    amounts={rows[h.symbol]}
                    error={stream.errors[h.symbol]}
                    convention={convention}
                    onEdit={setEditing}
                  />
                ))}
              </tbody>
            </table>
          </div>
          <p className="text-xs text-slate-500">
            {fx && wantRate && (
              <>
                1 USD = {formatAmount(fx.rate, 'USD')} KRW, as of {new Date(fx.time * 1000).toLocaleString('en-GB', { dateStyle: 'medium', timeStyle: 'short' })}.{' '}
              </>
            )}
            Day change covers each market's latest session. Gains compare price with your average cost
            {wantRate && ', converted at the current rate; currency gains or losses are not included'}. Dividends, fees and taxes are not
            included.
          </p>
        </>
      )}
    </div>
  )
}

interface DeltaProps {
  label: string
  change: number
  percent: number
  currency: Currency
  convention: Convention
}

function Delta({ label, change, percent, currency, convention }: DeltaProps) {
  return (
    <div className="flex gap-1.5">
      <dt className="text-slate-400">{label}</dt>
      <dd className={`tabular-nums ${toneClass(palette(convention, currency === 'KRW' ? 'KR' : 'US'), change)}`}>
        {formatChange(change, currency)} ({formatPercent(percent)})
      </dd>
    </div>
  )
}

interface RowProps {
  holding: Holding
  quote: Quote | undefined
  amounts: Amounts | undefined
  error: string | undefined
  convention: Convention
  onEdit(sym: Symbol): void
}

function Row({ holding, quote, amounts, error, convention, onEdit }: RowProps) {
  const { symbol, shares, avgCost, buyDate } = holding
  const currency = currencyOf(symbol)
  const colors = palette(convention, regionOf(symbol))
  const delta = (change: number, percent: number) => (
    <span className={toneClass(colors, change)}>
      <span className="block">{formatChange(change, currency)}</span>
      <span className="block text-xs">{formatPercent(percent)}</span>
    </span>
  )
  const none = <span className="text-slate-500">—</span>
  return (
    <tr className="hover:bg-slate-900">
      <th scope="row" className="px-3 py-2 text-left font-normal">
        <span className="flex items-center gap-1.5 font-mono font-medium">
          {symbol}
          {quote?.stale && <StaleDot />}
        </span>
        <span className="block max-w-48 truncate text-xs text-slate-400">
          {error ? <span className="text-rose-400">{error}</span> : (quote?.name ?? ' ')}
        </span>
      </th>
      <td className="px-3 py-2 text-right">
        {shares.toLocaleString('en-US', { maximumFractionDigits: 8 })}
        {buyDate && <span className="block text-xs text-slate-500">since {buyDate}</span>}
      </td>
      <td className="px-3 py-2 text-right">{formatPrice(avgCost, currency)}</td>
      <td className="px-3 py-2 text-right">{quote ? formatPrice(quote.price, currency) : none}</td>
      <td className="px-3 py-2 text-right font-medium">{amounts ? formatPrice(amounts.value, currency) : none}</td>
      <td className="px-3 py-2 text-right">{amounts ? delta(amounts.dayChange, amounts.dayPercent) : none}</td>
      <td className="px-3 py-2 text-right">{amounts ? delta(amounts.gain, amounts.gainPercent) : none}</td>
      <td className="text-right">
        <Button onClick={() => onEdit(symbol)} aria-label={`Edit ${symbol}`}>
          Edit
        </Button>
      </td>
    </tr>
  )
}
