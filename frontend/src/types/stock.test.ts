import { describe, expect, it } from 'vitest'
import { displayCurrency, isIndex, regionOf } from './stock'

describe('symbol helpers', () => {
  it('maps regions, including indices', () => {
    expect(regionOf('AAPL')).toBe('US')
    expect(regionOf('005930.KS')).toBe('KR')
    expect(regionOf('^GSPC')).toBe('US')
    expect(regionOf('^VIX')).toBe('US')
    expect(regionOf('^KS11')).toBe('KR')
    expect(regionOf('^KQ11')).toBe('KR')
  })

  it('recognizes only supported indices', () => {
    expect(isIndex('^GSPC')).toBe(true)
    expect(isIndex('^N225')).toBe(false)
    expect(isIndex('SPY')).toBe(false)
    expect(isIndex('toString')).toBe(false) // no prototype keys
  })

  it('formats indices as points', () => {
    expect(displayCurrency('^KS11', 'KRW')).toBe('')
    expect(displayCurrency('005930.KS', 'KRW')).toBe('KRW')
  })
})
