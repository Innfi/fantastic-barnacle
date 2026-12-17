import { describe, expect, it } from 'vitest'
import type { Candle, Quote } from '../types/stock'
import { computeStats } from './stats'

const DAY = 86_400
const bar = (time: number, low: number, high: number, open = low): Candle => ({
  time,
  open,
  high,
  low,
  close: high,
  volume: 1,
})
const quote = (marketTime: number, price: number): Quote => ({
  symbol: 'AAPL',
  name: '',
  exchange: '',
  currency: 'USD',
  price,
  prevClose: 99,
  change: 0,
  changePercent: 0,
  dayHigh: 105,
  dayLow: 98,
  volume: 1234,
  marketTime,
  source: 'mock',
  stale: false,
})

describe('computeStats', () => {
  const t0 = 1_800_000_000 // today's session start
  const daily = [bar(t0 - 400 * DAY, 10, 500), bar(t0 - 200 * DAY, 80, 150), bar(t0 - DAY, 90, 110), bar(t0, 97, 104, 100)]

  it('takes open from today’s bar and 52w from the last year only', () => {
    const s = computeStats(quote(t0 + 3600, 103), daily)
    expect(s).toEqual({ open: 100, dayLow: 98, dayHigh: 105, prevClose: 99, volume: 1234, low52: 80, high52: 150 })
  })

  it('extends the 52w range with the live price', () => {
    const s = computeStats(quote(t0 + 3600, 160), daily)
    expect(s.high52).toBe(160)
  })

  it('has no open when the daily bars lag behind the quote', () => {
    const s = computeStats(quote(t0 + DAY + 3600, 103), daily)
    expect(s.open).toBeNull()
  })

  it('handles missing history', () => {
    const s = computeStats(quote(t0, 103), [])
    expect(s).toMatchObject({ open: null, low52: null, high52: null })
  })
})
