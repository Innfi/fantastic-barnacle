import { describe, expect, it } from 'vitest'
import { isConvention, palette, toneClass } from './colors'

describe('colors', () => {
  it('auto follows the market', () => {
    expect(palette('auto', 'US').upText).toBe('text-emerald-400')
    expect(palette('auto', 'KR').upText).toBe('text-red-400')
    expect(palette('auto', 'KR').downText).toBe('text-blue-400')
  })

  it('explicit conventions apply to every market', () => {
    expect(palette('kr', 'US').up).toBe(palette('auto', 'KR').up)
    expect(palette('us', 'KR').up).toBe(palette('auto', 'US').up)
  })

  it('tones by sign', () => {
    const p = palette('us', 'US')
    expect(toneClass(p, 1)).toBe(p.upText)
    expect(toneClass(p, -1)).toBe(p.downText)
    expect(toneClass(p, 0)).toBe('text-slate-400')
  })

  it('validates stored values', () => {
    expect(isConvention('kr')).toBe(true)
    expect(isConvention('KR')).toBe(false)
    expect(isConvention(null)).toBe(false)
  })
})
