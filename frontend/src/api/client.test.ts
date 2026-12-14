import { afterEach, describe, expect, it, vi } from 'vitest'
import { ApiError, getHistory, getQuotes, search, streamURL } from './client'

function mockFetch(status: number, body: unknown, contentType = 'application/json') {
  const fn = vi.fn(async (_url: string, _init?: RequestInit) =>
    new Response(typeof body === 'string' ? body : JSON.stringify(body), {
      status,
      headers: { 'Content-Type': contentType },
    }),
  )
  vi.stubGlobal('fetch', fn)
  return fn
}

afterEach(() => vi.unstubAllGlobals())

describe('api client', () => {
  it('keeps commas literal in symbol lists', async () => {
    const fn = mockFetch(200, { asOf: 1, quotes: [], errors: {} })
    await getQuotes(['AAPL', '005930.KS'])
    expect(fn.mock.calls[0][0]).toBe('/api/quotes?symbols=AAPL,005930.KS')
    expect(streamURL(['AAPL', '005930.KS'])).toBe('/api/stream?symbols=AAPL,005930.KS')
  })

  it('builds history URL with range and interval', async () => {
    const fn = mockFetch(200, { candles: [] })
    await getHistory('005930.KS', '1mo', '1d')
    expect(fn.mock.calls[0][0]).toBe('/api/history/005930.KS?range=1mo&interval=1d')
  })

  it('unwraps search results and encodes the query', async () => {
    const fn = mockFetch(200, { results: [{ symbol: 'AAPL', name: 'Apple', exchange: 'NMS', type: 'EQUITY' }] })
    const rs = await search('s&p 500')
    expect(fn.mock.calls[0][0]).toBe('/api/search?q=s%26p+500')
    expect(rs).toHaveLength(1)
  })

  it('throws ApiError with the backend message', async () => {
    mockFetch(404, { error: 'symbol not found' })
    const err = await getHistory('ZZZZ', '1mo', '1d').catch((e: unknown) => e)
    expect(err).toBeInstanceOf(ApiError)
    expect(err).toMatchObject({ status: 404, message: 'symbol not found' })
  })

  it('falls back to status text for non-JSON errors', async () => {
    mockFetch(502, '<html>Bad Gateway</html>', 'text/html')
    await expect(search('x')).rejects.toMatchObject({ status: 502, message: '502' })
  })
})
