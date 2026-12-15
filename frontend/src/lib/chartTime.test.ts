import { describe, expect, it } from 'vitest'
import { formatChartTime, MARKET_TZ, toChartTime, tzOffsetSeconds } from './chartTime'

const at = (iso: string) => Date.parse(iso) / 1000

describe('chart time', () => {
  it('computes exchange offsets including DST', () => {
    expect(tzOffsetSeconds(at('2026-12-09T14:30:00Z'), MARKET_TZ.US)).toBe(-5 * 3600)
    expect(tzOffsetSeconds(at('2026-07-09T13:30:00Z'), MARKET_TZ.US)).toBe(-4 * 3600)
    expect(tzOffsetSeconds(at('2026-12-09T00:00:00Z'), MARKET_TZ.KR)).toBe(9 * 3600)
  })

  it('shifts so the UTC wall clock reads exchange-local time', () => {
    // US open 09:30 ET
    expect(new Date(toChartTime(at('2026-12-09T14:30:00Z'), MARKET_TZ.US) * 1000).toISOString()).toBe(
      '2026-12-09T09:30:00.000Z',
    )
    // KR daily bar stamped 09:00 KST = 00:00 UTC: stays on the right date
    expect(new Date(toChartTime(at('2026-12-10T00:00:00Z'), MARKET_TZ.KR) * 1000).toISOString()).toBe(
      '2026-12-10T09:00:00.000Z',
    )
  })

  it('formats labels', () => {
    const t = toChartTime(at('2026-12-09T14:35:00Z'), MARKET_TZ.US)
    expect(formatChartTime(t, true)).toMatch(/^Wed,? 9 Dec,? 09:35$/)
    expect(formatChartTime(t, false)).toMatch(/^Wed,? 9 Dec,? 2026$/)
  })
})
