import { describe, expect, it } from 'vitest'
import { addSymbol, loadWatchlist, MAX_SYMBOLS, removeSymbol, saveWatchlist, SEED, STORAGE_KEY } from './watchlist'

function memoryStorage(initial?: string) {
  const data = new Map<string, string>()
  if (initial !== undefined) data.set(STORAGE_KEY, initial)
  return {
    data,
    getItem: (k: string) => data.get(k) ?? null,
    setItem: (k: string, v: string) => void data.set(k, v),
  }
}

describe('watchlist storage', () => {
  it('seeds on first visit or unreadable data', () => {
    expect(loadWatchlist(memoryStorage())).toEqual(SEED)
    expect(loadWatchlist(memoryStorage('{not json'))).toEqual(SEED)
    expect(loadWatchlist(memoryStorage('{"a":1}'))).toEqual(SEED)
    expect(loadWatchlist(undefined)).toEqual(SEED)
  })

  it('keeps an intentionally empty list', () => {
    expect(loadWatchlist(memoryStorage('[]'))).toEqual([])
  })

  it('sanitizes stored entries', () => {
    const s = memoryStorage(JSON.stringify(['aapl', 'AAPL', 42, '005930', '005930.ks', 'bad symbol']))
    expect(loadWatchlist(s)).toEqual(['AAPL', '005930.KS'])
  })

  it('round-trips', () => {
    const s = memoryStorage()
    saveWatchlist(s, ['MSFT', '000660.KS'])
    expect(loadWatchlist(s)).toEqual(['MSFT', '000660.KS'])
  })

  it('survives a throwing storage', () => {
    const throwing = {
      getItem: () => {
        throw new Error('denied')
      },
      setItem: () => {
        throw new Error('quota')
      },
    }
    expect(loadWatchlist(throwing)).toEqual(SEED)
    expect(() => saveWatchlist(throwing, ['AAPL'])).not.toThrow()
  })
})

describe('watchlist ops', () => {
  it('adds canonical, ignores duplicates and invalid', () => {
    const a = addSymbol([], 'aapl')
    expect(a).toEqual(['AAPL'])
    expect(addSymbol(a, 'AAPL')).toBe(a)
    expect(addSymbol(a, '005930')).toBe(a)
  })

  it('caps at MAX_SYMBOLS', () => {
    const full = Array.from({ length: MAX_SYMBOLS }, (_, i) => `${String(i).padStart(6, '0')}.KS`)
    expect(addSymbol(full, 'AAPL')).toBe(full)
  })

  it('removes', () => {
    const list = ['AAPL', 'MSFT']
    expect(removeSymbol(list, 'AAPL')).toEqual(['MSFT'])
    expect(removeSymbol(list, 'NVDA')).toBe(list)
  })
})
