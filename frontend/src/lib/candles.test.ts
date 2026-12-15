import { describe, expect, it } from 'vitest'
import type { Candle, Quote } from '../types/stock'
import { applyQuote } from './candles'

const DAY = 86_400
const bar = (time: number, close: number, volume = 100): Candle => ({
  time,
  open: close,
  high: close + 1,
  low: close - 1,
  close,
  volume,
})
const quote = (marketTime: number, price: number, extra: Partial<Quote> = {}): Quote => ({
  symbol: 'AAPL',
  name: '',
  exchange: '',
  currency: 'USD',
  price,
  prevClose: 0,
  change: 0,
  changePercent: 0,
  dayHigh: 0,
  dayLow: 0,
  volume: 0,
  marketTime,
  source: 'mock',
  stale: false,
  ...extra,
})

describe('applyQuote', () => {
  const open = 1_000_000 // last bar start
  const candles = [bar(open - DAY, 9), bar(open, 10)]

  it('updates the last daily bar', () => {
    const out = applyQuote(candles, quote(open + 6 * 3600, 12, { dayLow: 8.5, volume: 500 }), '1d')
    expect(out).not.toBe(candles)
    expect(out[0]).toBe(candles[0])
    expect(out[1]).toEqual({ time: open, open: 10, high: 12, low: 8.5, close: 12, volume: 500 })
  })

  it('keeps weekly volume', () => {
    const out = applyQuote(candles, quote(open + 2 * DAY, 10.5, { volume: 5 }), '1wk')
    expect(out[1]).toMatchObject({ close: 10.5, high: 11, low: 9, volume: 100 })
  })

  it('ignores quotes outside the last bar period', () => {
    expect(applyQuote(candles, quote(open - 60, 12), '1d')).toBe(candles) // before
    expect(applyQuote(candles, quote(open + DAY, 12), '1d')).toBe(candles) // next session
  })

  it('ignores intraday intervals, missing quotes, empty series', () => {
    expect(applyQuote(candles, quote(open + 60, 12), '5m')).toBe(candles)
    expect(applyQuote(candles, undefined, '1d')).toBe(candles)
    expect(applyQuote([], quote(open, 12), '1d')).toEqual([])
  })

  it('returns the same array when nothing changes', () => {
    expect(applyQuote(candles, quote(open + 60, 10), '1d')).toBe(candles)
  })
})
