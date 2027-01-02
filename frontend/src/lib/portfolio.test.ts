import { describe, expect, it } from 'vitest'
import type { Quote } from '../types/stock'
import {
  convert, type Holding, loadPortfolio, MAX_HOLDINGS, needsRate, parseAmount, type Portfolio, PORTFOLIO_KEY, savePortfolio, upsertHolding, valuate,
} from './portfolio'

const quote = (symbol: string, price: number, change: number) => ({ symbol, price, change }) as Quote
const AAPL: Holding = { symbol: 'AAPL', shares: 10, avgCost: 100 }
const SAMSUNG: Holding = { symbol: '005930.KS', shares: 100, avgCost: 50_000 }
const folio = (over: Partial<Portfolio> = {}): Portfolio => ({ holdings: [AAPL, SAMSUNG], goal: null, currency: 'KRW', ...over })
const QUOTES = { AAPL: quote('AAPL', 150, 50), '005930.KS': quote('005930.KS', 60_000, -1_000) }

function memoryStorage(initial?: string) {
  const data = new Map<string, string>()
  if (initial !== undefined) data.set(PORTFOLIO_KEY, initial)
  return { getItem: (k: string) => data.get(k) ?? null, setItem: (k: string, v: string) => void data.set(k, v) }
}

describe('parseAmount', () => {
  it('reads plain and grouped numbers', () => {
    expect(['10', ' 1,234.5 ', '0.25', '.5', '100,000,000', '1000.'].map(parseAmount)).toEqual([10, 1234.5, 0.25, 0.5, 1e8, 1000])
  })
  it('refuses anything ambiguous or not positive', () => {
    for (const s of ['', '.', '0', '-1', '1,5', '1,23,456', '1e3', 'abc', '1.2.3', ',100']) expect(parseAmount(s), s).toBeNull()
  })
})

describe('portfolio storage', () => {
  it('is empty when missing or unreadable', () => {
    for (const raw of [undefined, '{bad', 'null', '5', '[]']) {
      expect(loadPortfolio(memoryStorage(raw))).toEqual({ holdings: [], goal: null, currency: 'KRW' })
    }
  })
  it('round-trips', () => {
    const s = memoryStorage()
    const p = folio({ holdings: [{ ...AAPL, buyDate: '2026-03-02' }], goal: { amount: 5, currency: 'USD' }, currency: 'USD' })
    savePortfolio(s, p)
    expect(loadPortfolio(s)).toEqual(p)
  })
  it('drops malformed parts and keeps the rest', () => {
    const raw = {
      holdings: [null, { symbol: '^GSPC', shares: 1, avgCost: 1 }, { ...AAPL, shares: -1 }, { ...AAPL, avgCost: '5' }, { ...SAMSUNG, buyDate: 'soon' }],
      goal: { amount: 0, currency: 'KRW' },
      currency: 'EUR',
    }
    expect(loadPortfolio(memoryStorage(JSON.stringify(raw)))).toEqual({ holdings: [SAMSUNG], goal: null, currency: 'KRW' })
  })
})

describe('upsertHolding', () => {
  it('appends, then replaces in place', () => {
    const list = upsertHolding(upsertHolding([], AAPL), SAMSUNG)
    expect(upsertHolding(list, { ...AAPL, shares: 3 })).toEqual([{ ...AAPL, shares: 3 }, SAMSUNG])
  })
  it('stops at the cap but still allows edits', () => {
    const full = Array.from({ length: MAX_HOLDINGS }, (_, i) => ({ ...AAPL, symbol: `A${String.fromCharCode(65 + i)}` }))
    expect(upsertHolding(full, AAPL)).toBe(full)
    expect(upsertHolding(full, { ...full[0], shares: 7 })[0].shares).toBe(7)
  })
})

describe('valuation', () => {
  it('converts both ways and only fails when a rate is needed', () => {
    expect(convert(2, 'USD', 'KRW', 1400)).toBe(2800)
    expect(convert(2800, 'KRW', 'USD', 1400)).toBe(2)
    expect(convert(5, 'KRW', 'KRW', null)).toBe(5)
    expect(convert(5, 'USD', 'KRW', null)).toBeNull()
  })

  it('totals both markets in the chosen currency', () => {
    const { total, rows, excluded } = valuate(folio(), QUOTES, 1000)
    // AAPL: $1,500 from $1,000, +$500 today. Samsung: ₩6M from ₩5M, -₩100K today.
    expect(rows.AAPL).toMatchObject({ value: 1500, gain: 500, gainPercent: 50, dayChange: 500, dayPercent: 50 })
    expect(excluded).toEqual([])
    expect(total).toMatchObject({ value: 7_500_000, gain: 1_500_000, gainPercent: 25, dayChange: 400_000 })
    expect(total!.dayPercent).toBeCloseTo((400 / 7100) * 100)
    expect(valuate(folio({ currency: 'USD' }), QUOTES, 1000).total).toMatchObject({ value: 7500, gainPercent: 25 })
  })

  it('reports holdings it could not include', () => {
    expect(valuate(folio(), QUOTES, null)).toMatchObject({ excluded: ['AAPL'], total: { value: 6_000_000 }, rows: { AAPL: { value: 1500 } } })
    expect(valuate(folio(), { AAPL: QUOTES.AAPL }, 1000).excluded).toEqual(['005930.KS'])
    expect(valuate(folio(), {}, 1000).total).toBeNull()
  })

  it('needs a rate only when currencies mix', () => {
    expect(needsRate(folio())).toBe(true)
    expect(needsRate(folio({ holdings: [SAMSUNG] }))).toBe(false)
    expect(needsRate(folio({ holdings: [SAMSUNG], goal: { amount: 1, currency: 'USD' } }))).toBe(true)
    expect(needsRate(folio({ holdings: [AAPL], currency: 'USD' }))).toBe(false)
  })
})
