// Holdings, goal and their valuation. Pure functions; the React hook lives in
// hooks/usePortfolio.ts.
import { isIndex, regionOf, type Quote, type Symbol } from '../types/stock'
import { parseSymbol } from './symbol'
import { MAX_SYMBOLS } from './watchlist'

export type Currency = 'KRW' | 'USD'

export interface Holding {
  symbol: Symbol
  shares: number
  /** Average cost per share, in the symbol's own currency. */
  avgCost: number
  /** First purchase, `YYYY-MM-DD`. */
  buyDate?: string
}

export interface Goal {
  amount: number
  currency: Currency
}

export interface Portfolio {
  holdings: readonly Holding[]
  goal: Goal | null
  /** Currency of the totals. */
  currency: Currency
}

export const PORTFOLIO_KEY = 'stockdash.portfolio'
/** Holdings share one stream subscription, so the same cap applies. */
export const MAX_HOLDINGS = MAX_SYMBOLS
const EMPTY: Portfolio = { holdings: [], goal: null, currency: 'KRW' }

export function isCurrency(v: unknown): v is Currency {
  return v === 'KRW' || v === 'USD'
}

/** Currency a symbol trades in. */
export function currencyOf(sym: Symbol): Currency {
  return regionOf(sym) === 'KR' ? 'KRW' : 'USD'
}

const isAmount = (v: unknown): v is number => typeof v === 'number' && Number.isFinite(v) && v > 0

/**
 * Positive number typed by the user, or null. Commas must be thousands
 * separators, so a decimal comma (`1,5`) is refused rather than read as 15.
 */
export function parseAmount(text: string): number | null {
  const s = text.trim()
  if (!/^(\d+|\d{1,3}(,\d{3})+)?(\.\d*)?$/.test(s)) return null
  const v = Number(s.replaceAll(',', ''))
  return s !== '' && isAmount(v) ? v : null
}

function isDate(v: unknown): v is string {
  return typeof v === 'string' && /^\d{4}-\d{2}-\d{2}$/.test(v) && !Number.isNaN(Date.parse(v))
}

function toHolding(v: unknown): Holding | null {
  if (typeof v !== 'object' || v === null) return null
  const { symbol, shares, avgCost, buyDate } = v as Record<string, unknown>
  const sym = typeof symbol === 'string' ? parseSymbol(symbol) : null
  if (!sym || isIndex(sym) || !isAmount(shares) || !isAmount(avgCost)) return null
  return { symbol: sym, shares, avgCost, ...(isDate(buyDate) && { buyDate }) }
}

/** Adds h, or replaces the holding of the same symbol in place. Invalid or over the cap → same array. */
export function upsertHolding(list: readonly Holding[], h: Holding): readonly Holding[] {
  const clean = toHolding(h)
  if (!clean) return list
  if (list.some((x) => x.symbol === clean.symbol)) return list.map((x) => (x.symbol === clean.symbol ? clean : x))
  return list.length >= MAX_HOLDINGS ? list : [...list, clean]
}

/** Stored portfolio; malformed parts are dropped. Missing or unreadable → empty. */
export function loadPortfolio(storage: Pick<Storage, 'getItem'> | undefined): Portfolio {
  try {
    const value: unknown = JSON.parse(storage?.getItem(PORTFOLIO_KEY) ?? 'null')
    if (typeof value !== 'object' || value === null) return EMPTY
    const { holdings, goal, currency } = value as Record<string, unknown>
    const g = (typeof goal === 'object' && goal !== null ? goal : {}) as Record<string, unknown>
    return {
      holdings: (Array.isArray(holdings) ? (holdings as Holding[]) : []).reduce(upsertHolding, EMPTY.holdings),
      goal: isAmount(g.amount) && isCurrency(g.currency) ? { amount: g.amount, currency: g.currency } : null,
      currency: isCurrency(currency) ? currency : EMPTY.currency,
    }
  } catch {
    return EMPTY
  }
}

export function savePortfolio(storage: Pick<Storage, 'setItem'> | undefined, p: Portfolio): void {
  try {
    storage?.setItem(PORTFOLIO_KEY, JSON.stringify(p))
  } catch {
    // quota exceeded / storage disabled: the portfolio just won't persist
  }
}

/** Converts using rate = won per dollar. Null when the rate is needed but unknown. */
export function convert(amount: number, from: Currency, to: Currency, rate: number | null): number | null {
  if (from === to) return amount
  if (rate === null) return null
  return from === 'USD' ? amount * rate : amount / rate
}

/** Whether showing p needs the exchange rate at all. */
export function needsRate(p: Portfolio): boolean {
  const used = new Set<Currency>(p.holdings.map((h) => currencyOf(h.symbol)))
  used.add(p.currency)
  if (p.goal) used.add(p.goal.currency)
  return used.size > 1
}

export interface Amounts {
  value: number
  gain: number
  gainPercent: number
  dayChange: number
  dayPercent: number
}

function amounts(value: number, cost: number, dayChange: number): Amounts {
  const before = value - dayChange
  return {
    value,
    gain: value - cost,
    gainPercent: ((value - cost) / cost) * 100,
    dayChange,
    dayPercent: before > 0 ? (dayChange / before) * 100 : 0,
  }
}

export interface Valuation {
  /** Per holding, in its own currency; absent without a quote. */
  rows: Record<Symbol, Amounts>
  /** Sum in the portfolio currency; null when nothing could be valued. */
  total: Amounts | null
  /** Holdings left out of total: no quote, or no rate to convert with. */
  excluded: Symbol[]
}

/**
 * Values p at the latest quotes. Cost and day change are converted at the
 * current rate too, so gains are price gains: what the exchange rate did since
 * the purchase is not known and not included.
 */
export function valuate(p: Portfolio, quotes: Record<Symbol, Quote>, rate: number | null): Valuation {
  const rows: Record<Symbol, Amounts> = {}
  const excluded: Symbol[] = []
  let value = 0
  let cost = 0
  let day = 0
  for (const { symbol, shares, avgCost } of p.holdings) {
    const quote = quotes[symbol]
    if (quote) rows[symbol] = amounts(quote.price * shares, avgCost * shares, quote.change * shares)
    const factor = convert(1, currencyOf(symbol), p.currency, rate)
    if (!quote || factor === null) {
      excluded.push(symbol)
      continue
    }
    value += quote.price * shares * factor
    cost += avgCost * shares * factor
    day += quote.change * shares * factor
  }
  return { rows, total: cost > 0 ? amounts(value, cost, day) : null, excluded }
}
