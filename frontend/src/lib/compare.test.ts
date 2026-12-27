import { describe, expect, it } from 'vitest'
import type { Insight } from '../types/stock'
import { COLUMNS, nextSort, sortSymbols } from './compare'

function insight(symbol: string, return1M: number | null): Insight {
  return {
    symbol,
    benchmark: '^GSPC',
    return1M,
    return3M: null,
    return6M: null,
    return1Y: null,
    excess6M: null,
    excess1Y: null,
    volatility: null,
    maxDrawdown: null,
    fromHigh52: null,
    vsSma50: null,
    vsSma200: null,
    adjusted: true,
    lastBar: 0,
    stale: false,
  }
}

const symbols = ['A', 'NONE', 'B', 'LOADING', 'C']
const insights = { A: insight('A', 0), NONE: insight('NONE', null), B: insight('B', -5), C: insight('C', 7) }

describe('sortSymbols', () => {
  it('sorts both ways with missing values last', () => {
    expect(sortSymbols(symbols, insights, { key: 'return1M', dir: 'desc' })).toEqual(['C', 'A', 'B', 'NONE', 'LOADING'])
    expect(sortSymbols(symbols, insights, { key: 'return1M', dir: 'asc' })).toEqual(['B', 'A', 'C', 'NONE', 'LOADING'])
  })

  it('keeps watchlist order without a sort and does not mutate the input', () => {
    expect(sortSymbols(symbols, insights, null)).toEqual(symbols)
    expect(symbols[0]).toBe('A')
  })
})

describe('nextSort', () => {
  it('cycles first direction, reverse, off', () => {
    const vol = COLUMNS.find((c) => c.key === 'volatility')!
    const first = nextSort({ key: 'return1M', dir: 'desc' }, vol)
    expect(first).toEqual({ key: 'volatility', dir: 'asc' })
    const second = nextSort(first, vol)
    expect(second).toEqual({ key: 'volatility', dir: 'desc' })
    expect(nextSort(second, vol)).toBeNull()
  })
})
