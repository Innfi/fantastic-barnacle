// Wire types mirroring backend/internal/stock and internal/api JSON.

/** Canonical symbol: `AAPL`, `005930.KS`, `<code>.KQ`. */
export type Symbol = string

export type Region = 'US' | 'KR'

export type Range = '1d' | '5d' | '1mo' | '6mo' | '1y' | '5y'
export type Interval = '5m' | '15m' | '1d' | '1wk'

export interface Quote {
  symbol: Symbol
  name: string
  exchange: string
  currency: string // USD | KRW
  price: number
  prevClose: number
  change: number
  changePercent: number
  dayHigh: number
  dayLow: number
  volume: number
  marketTime: number // unix seconds of last trade
  source: string
  stale: boolean
}

export interface Candle {
  time: number // bar start, unix seconds
  open: number
  high: number
  low: number
  close: number
  volume: number
}

export interface Series {
  symbol: Symbol
  currency: string
  range: Range
  interval: Interval
  candles: Candle[] // ascending by time
  source: string
  stale: boolean
}

export interface SearchResult {
  symbol: Symbol
  name: string
  exchange: string
  type: string // EQUITY | ETF
}

/** Body of GET /api/fx: one `base` costs `rate` `quote`. */
export interface FXRate {
  base: 'USD'
  quote: 'KRW'
  rate: number
  time: number // unix seconds of the rate
  stale: boolean
}

/** Body of GET /api/quotes and the SSE `quotes` event. */
export interface QuotesResponse {
  asOf: number
  quotes: Quote[]
  errors: Record<Symbol, string>
}

/**
 * One symbol's comparison metrics over about a year of daily bars. Values are
 * percentages; null means not enough history (or no benchmark for excess*).
 */
export interface Insight {
  symbol: Symbol
  benchmark: string // '' for indices
  return1M: number | null
  return3M: number | null
  return6M: number | null
  return1Y: number | null
  excess6M: number | null // percentage points vs benchmark, price only
  excess1Y: number | null
  volatility: number | null
  maxDrawdown: number | null
  fromHigh52: number | null
  vsSma50: number | null
  vsSma200: number | null
  adjusted: boolean // returns include dividends
  lastBar: number // unix seconds
  stale: boolean
}

/** Body of GET /api/insights. */
export interface InsightsResponse {
  asOf: number
  insights: Insight[]
  errors: Record<Symbol, string>
}

export interface MarketStatus {
  open: boolean
  nextOpen?: number // unix seconds; set when closed
  nextClose?: number // unix seconds; set when open
}

/** SSE `market` event. */
export type MarketSnapshot = Record<Region, MarketStatus>

/** SSE `error` event: the whole quote batch failed; the stream stays open. */
export interface StreamError {
  message: string
}

/** UI range buttons → backend range/interval (PLAN.md "Range → Yahoo params"). */
export const RANGES = [
  { label: '1D', range: '1d', interval: '5m' },
  { label: '5D', range: '5d', interval: '15m' },
  { label: '1M', range: '1mo', interval: '1d' },
  { label: '6M', range: '6mo', interval: '1d' },
  { label: '1Y', range: '1y', interval: '1d' },
  { label: '5Y', range: '5y', interval: '1wk' },
] as const satisfies readonly { label: string; range: Range; interval: Interval }[]

export type RangeLabel = (typeof RANGES)[number]['label']

export function rangeOf(label: RangeLabel): (typeof RANGES)[number] {
  return RANGES.find((r) => r.label === label)!
}

/** Supported market indices (mirror of backend provider.SupportedIndices). */
export const INDICES: Readonly<Record<string, { name: string; region: Region }>> = {
  '^GSPC': { name: 'S&P 500', region: 'US' },
  '^VIX': { name: 'CBOE Volatility Index', region: 'US' },
  '^KS11': { name: 'KOSPI Composite Index', region: 'KR' },
  '^KQ11': { name: 'KOSDAQ Composite Index', region: 'KR' },
}

export function isIndex(sym: Symbol): boolean {
  return Object.hasOwn(INDICES, sym)
}

/** Trading-hours region of a canonical symbol (.KS/.KQ and KR indices → KR, else US). */
export function regionOf(sym: Symbol): Region {
  if (isIndex(sym)) return INDICES[sym].region
  return /\.(KS|KQ)$/i.test(sym) ? 'KR' : 'US'
}

/**
 * Currency to format a symbol's values with. Indices are points, not money:
 * '' formats as a plain 2-decimal number without a currency sign.
 */
export function displayCurrency(sym: Symbol, currency: string): string {
  return isIndex(sym) ? '' : currency
}
