import { describe, expect, it } from 'vitest'
import { formatChange, formatClock, formatPercent, formatPrice } from './format'

describe('format', () => {
  it('formats prices per currency', () => {
    expect(formatPrice(235.634, 'USD')).toBe('$235.63')
    expect(formatPrice(71000, 'KRW')).toBe('₩71,000')
    expect(formatPrice(12.5, '')).toBe('12.50')
  })

  it('signs changes and percents', () => {
    expect(formatChange(4.234, 'USD')).toBe('+4.23')
    expect(formatChange(-1500, 'KRW')).toBe('-1,500')
    expect(formatChange(0, 'USD')).toBe('0.00')
    expect(formatPercent(1.834)).toBe('+1.83%')
    expect(formatPercent(-0.4)).toBe('-0.40%')
  })

  it('formats clock as HH:MM:SS regardless of OS locale', () => {
    expect(formatClock(0)).toMatch(/^\d{2}:\d{2}:\d{2}$/)
  })
})
