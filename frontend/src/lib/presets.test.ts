import { describe, expect, it } from 'vitest'
import { BUILTIN, deletePreset, findPreset, loadPresets, MAX_NAME_LENGTH, type Preset, PRESETS_KEY, sameSymbols, savePresets, upsertPreset } from './presets'
import { MAX_SYMBOLS, sanitize } from './watchlist'

function memoryStorage(initial?: string) {
  const data = new Map<string, string>()
  if (initial !== undefined) data.set(PRESETS_KEY, initial)
  return {
    getItem: (k: string) => data.get(k) ?? null,
    setItem: (k: string, v: string) => void data.set(k, v),
  }
}

describe('preset storage', () => {
  it('is empty when missing or unreadable', () => {
    for (const raw of [undefined, '{not json', '{"a":1}', 'null']) {
      expect(loadPresets(memoryStorage(raw))).toEqual([])
    }
    expect(loadPresets(undefined)).toEqual([])
  })

  it('drops malformed presets and bad symbols', () => {
    const stored = [
      null,
      { name: 'No symbols' },
      { name: 5, symbols: ['AAPL'] },
      { name: ' ', symbols: ['AAPL'] },
      { name: 'All bad', symbols: ['bad symbol', 1] },
      { name: 'Mine', symbols: ['aapl', 'AAPL', 'bad symbol', '005930.ks'] },
    ]
    expect(loadPresets(memoryStorage(JSON.stringify(stored)))).toEqual([
      { name: 'Mine', symbols: ['AAPL', '005930.KS'] },
    ])
  })

  it('round-trips', () => {
    const s = memoryStorage()
    const presets = [{ name: 'Mine', symbols: ['MSFT', '^VIX'] }]
    savePresets(s, presets)
    expect(loadPresets(s)).toEqual(presets)
  })

  it('survives a throwing storage', () => {
    const fail = () => {
      throw new Error('denied')
    }
    expect(loadPresets({ getItem: fail })).toEqual([])
    expect(() => savePresets({ setItem: fail }, [])).not.toThrow()
  })
})

describe('preset ops', () => {
  const list: Preset[] = [
    { name: 'One', symbols: ['AAPL'] },
    { name: 'Two', symbols: ['MSFT'] },
  ]

  it('built-ins contain only valid canonical symbols', () => {
    for (const p of BUILTIN) expect(sanitize(p.symbols)).toEqual(p.symbols)
  })

  it('appends a snapshot under a clean name', () => {
    const symbols = ['NVDA']
    const out = upsertPreset(list, '  My   list ', symbols)
    symbols.push('AAPL')
    expect(out).toEqual([...list, { name: 'My list', symbols: ['NVDA'] }])
    expect(upsertPreset([], 'x'.repeat(100), ['AAPL'])[0].name).toHaveLength(MAX_NAME_LENGTH)
  })

  it('replaces the same name in place, ignoring case', () => {
    expect(upsertPreset(list, 'one', ['NVDA'])).toEqual([{ name: 'one', symbols: ['NVDA'] }, list[1]])
  })

  it('rejects blank and built-in names, and empty lists', () => {
    expect(upsertPreset(list, '  ', ['AAPL'])).toBe(list)
    expect(upsertPreset(list, 'KOREA', ['AAPL'])).toBe(list)
    expect(upsertPreset(list, 'Three', [])).toBe(list)
  })

  it('caps symbols', () => {
    const many = Array.from({ length: MAX_SYMBOLS + 5 }, (_, i) => `${String(i).padStart(6, '0')}.KS`)
    expect(upsertPreset([], 'Many', many)[0].symbols).toHaveLength(MAX_SYMBOLS)
  })

  it('finds and deletes', () => {
    expect(findPreset(list, ' TWO ')).toBe(list[1])
    expect(deletePreset(list, 'One')).toEqual([list[1]])
    expect(deletePreset(list, 'Nope')).toBe(list)
  })

  it('compares symbols ignoring order', () => {
    expect(sameSymbols(['AAPL', 'MSFT'], ['MSFT', 'AAPL'])).toBe(true)
    expect(sameSymbols(['AAPL'], ['AAPL', 'MSFT'])).toBe(false)
    expect(sameSymbols(['AAPL', 'NVDA'], ['AAPL', 'MSFT'])).toBe(false)
  })
})
