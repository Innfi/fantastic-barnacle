// Wire types mirroring backend/internal/provider and internal/api JSON.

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

/** Body of GET /api/quotes and the SSE `quotes` event. */
export interface QuotesResponse {
  asOf: number
  quotes: Quote[]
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

/** Trading-hours region of a canonical symbol (.KS/.KQ → KR, else US). */
export function regionOf(sym: Symbol): Region {
  return /\.(KS|KQ)$/i.test(sym) ? 'KR' : 'US'
}
