import { describe, expect, it } from 'vitest'
import { isBareKRCode, parseSymbol } from './symbol'

describe('parseSymbol (mirrors backend ParseSymbol)', () => {
  it.each([
    ['AAPL', 'AAPL'],
    [' aapl ', 'AAPL'],
    ['brk-b', 'BRK-B'],
    ['005930.ks', '005930.KS'],
    ['0001A0.KQ', '0001A0.KQ'],
    ['^GSPC', '^GSPC'],
    ['^vix', '^VIX'],
    [' ^ks11', '^KS11'],
    ['^KQ11', '^KQ11'],
  ])('%j → %j', (input, want) => expect(parseSymbol(input)).toBe(want))

  it.each(['', '005930', '05930.KS', 'TOOLONG', 'BRK.B', 'AAPL.TO', '005930-USD', 'A1', '^N225', '^SPX', '^', '^GSPC.KS'])(
    'rejects %j',
    (input) => expect(parseSymbol(input)).toBeNull(),
  )

  it('detects bare KR codes', () => {
    expect(isBareKRCode(' 005930 ')).toBe(true)
    expect(isBareKRCode('005930.KS')).toBe(false)
    expect(isBareKRCode('AAPL')).toBe(false)
  })
})
