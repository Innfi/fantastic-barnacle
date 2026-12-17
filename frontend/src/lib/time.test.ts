import { describe, expect, it } from 'vitest'
import { formatDuration, formatMarketTime } from './time'

describe('time', () => {
  it('formats in the exchange timezone', () => {
    const t = Date.parse('2026-12-09T21:00:00Z') / 1000
    expect(formatMarketTime(t, 'US')).toMatch(/^Wed,? 9 Dec,? 16:00 ET$/)
    expect(formatMarketTime(t, 'KR')).toMatch(/^Thu,? 10 Dec,? 06:00 KST$/)
  })

  it('formats countdowns', () => {
    expect(formatDuration(30)).toBe('<1m')
    expect(formatDuration(45 * 60)).toBe('45m')
    expect(formatDuration(3 * 3600 + 12 * 60 + 5)).toBe('3h 12m')
    expect(formatDuration(2 * 86400 + 4 * 3600)).toBe('2d 4h')
  })
})
