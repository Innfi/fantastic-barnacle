import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import type { Quote, QuotesResponse } from '../types/stock'
import {
  initialStreamState,
  openQuoteStream,
  RETRY_MAX_MS,
  RETRY_MIN_MS,
  streamReducer,
  type EventSourceLike,
  type StreamAction,
  type StreamDeps,
} from './quoteStream'

class FakeEventSource implements EventSourceLike {
  readyState = 0
  closed = false
  private listeners = new Map<string, ((e: Event) => void)[]>()
  readonly url: string

  constructor(url: string) {
    this.url = url
  }

  addEventListener(type: string, fn: (e: Event) => void) {
    this.listeners.set(type, [...(this.listeners.get(type) ?? []), fn])
  }

  close() {
    this.closed = true
    this.readyState = 2
  }

  emit(type: string, data?: unknown) {
    const e = data === undefined ? new Event(type) : new MessageEvent(type, { data: JSON.stringify(data) })
    for (const fn of this.listeners.get(type) ?? []) fn(e)
  }

  open() {
    this.readyState = 1
    this.emit('open')
  }
}

const quote = (symbol: string, price: number): Quote => ({
  symbol,
  name: symbol,
  exchange: 'X',
  currency: 'USD',
  price,
  prevClose: price,
  change: 0,
  changePercent: 0,
  dayHigh: price,
  dayLow: price,
  volume: 0,
  marketTime: 0,
  source: 'mock',
  stale: false,
})

const snapshot = (asOf: number, ...quotes: Quote[]): QuotesResponse => ({ asOf, quotes, errors: {} })

function setup(fetchQuotes: StreamDeps['fetchQuotes'] = () => new Promise(() => {})) {
  const sources: FakeEventSource[] = []
  const actions: StreamAction[] = []
  const deps: StreamDeps = {
    createEventSource: (url) => {
      const es = new FakeEventSource(url)
      sources.push(es)
      return es
    },
    fetchQuotes,
    setTimeout: (fn, ms) => setTimeout(fn, ms),
    clearTimeout: (h) => clearTimeout(h as ReturnType<typeof setTimeout>),
  }
  const close = openQuoteStream(['AAPL', '005930.KS'], (a) => actions.push(a), deps)
  const types = () => actions.map((a) => a.type)
  return { sources, actions, types, close, last: () => sources[sources.length - 1] }
}

beforeEach(() => vi.useFakeTimers())
afterEach(() => vi.useRealTimers())

describe('openQuoteStream', () => {
  it('connects to the stream URL and forwards events', () => {
    const { sources, actions, types } = setup()
    expect(sources[0].url).toBe('/api/stream?symbols=AAPL,005930.KS')
    sources[0].open()
    sources[0].emit('market', { US: { open: true }, KR: { open: false } })
    sources[0].emit('quotes', snapshot(1, quote('AAPL', 1)))
    expect(types()).toEqual(['connecting', 'open', 'market', 'quotes'])
    expect(actions[3]).toMatchObject({ data: { asOf: 1 } })
  })

  it('tells the server error event apart from connection errors', () => {
    const { sources, actions, types } = setup()
    sources[0].open()
    sources[0].emit('error', { message: 'data source unavailable' })
    expect(actions.at(-1)).toEqual({ type: 'batchError', message: 'data source unavailable' })

    sources[0].readyState = 0 // browser auto-reconnecting
    sources[0].emit('error')
    expect(types().at(-1)).toBe('reconnecting')
    expect(sources).toHaveLength(1) // the browser handles this one
  })

  it('retries a refused connection with backoff and shows a snapshot meanwhile', async () => {
    const fetchQuotes = vi.fn().mockResolvedValue(snapshot(7, quote('AAPL', 2)))
    const { sources, actions, types, last } = setup(fetchQuotes)

    sources[0].close() // non-200: browser gives up
    sources[0].emit('error')
    expect(actions.at(-1)).toMatchObject({ type: 'failed', message: expect.stringContaining('5s') })
    await vi.waitFor(() => expect(types().at(-1)).toBe('quotes'))
    expect(fetchQuotes).toHaveBeenCalledWith(['AAPL', '005930.KS'], expect.any(AbortSignal))

    vi.advanceTimersByTime(RETRY_MIN_MS)
    expect(sources).toHaveLength(2)

    last().close()
    last().emit('error')
    expect(actions.findLast((a) => a.type === 'failed')).toMatchObject({ message: expect.stringContaining('10s') })
    vi.advanceTimersByTime(RETRY_MIN_MS)
    expect(sources).toHaveLength(2) // still waiting: doubled
    vi.advanceTimersByTime(RETRY_MIN_MS)
    expect(sources).toHaveLength(3)

    last().open() // success resets backoff
    last().close()
    last().emit('error')
    expect(actions.findLast((a) => a.type === 'failed')).toMatchObject({ message: expect.stringContaining('5s') })
  })

  it('caps backoff', () => {
    const { last } = setup()
    for (let i = 0; i < 10; i++) {
      last().close()
      last().emit('error')
      vi.advanceTimersByTime(RETRY_MAX_MS)
    }
    const before = last()
    before.close()
    before.emit('error')
    vi.advanceTimersByTime(RETRY_MAX_MS - 1)
    expect(last()).toBe(before)
    vi.advanceTimersByTime(1)
    expect(last()).not.toBe(before)
  })

  it('reports the snapshot error when the backend is down', async () => {
    const { sources, actions } = setup(() => Promise.reject(new Error('502 Bad Gateway')))
    sources[0].close()
    sources[0].emit('error')
    await vi.waitFor(() =>
      expect(actions.at(-1)).toEqual({ type: 'failed', message: '502 Bad Gateway; retrying in 5s' }),
    )
  })

  it('close stops everything', async () => {
    let resolve!: (r: QuotesResponse) => void
    const { sources, actions, close } = setup(() => new Promise((r) => (resolve = r)))
    sources[0].close()
    sources[0].emit('error')
    const n = actions.length
    close()
    resolve(snapshot(1))
    await Promise.resolve()
    vi.advanceTimersByTime(RETRY_MAX_MS)
    expect(sources).toHaveLength(1)
    expect(actions).toHaveLength(n)
  })

  it('closes the live EventSource on close', () => {
    const { sources, close } = setup()
    sources[0].open()
    close()
    expect(sources[0].closed).toBe(true)
  })
})

describe('streamReducer', () => {
  it('replaces quotes per snapshot and keeps them across reconnects', () => {
    let s = streamReducer(initialStreamState, { type: 'open' })
    s = streamReducer(s, { type: 'quotes', data: { ...snapshot(1, quote('AAPL', 1), quote('MSFT', 2)), errors: { X: 'nf' } } })
    s = streamReducer(s, { type: 'quotes', data: snapshot(2, quote('AAPL', 3)) })
    expect(Object.keys(s.quotes)).toEqual(['AAPL'])
    expect(s.errors).toEqual({})
    s = streamReducer(s, { type: 'reconnecting' })
    s = streamReducer(s, { type: 'paused' })
    expect(s.quotes.AAPL.price).toBe(3)
    expect(s.status).toBe('paused')
  })

  it('clears batch errors on the next snapshot and conn errors on open', () => {
    let s = streamReducer(initialStreamState, { type: 'batchError', message: 'boom' })
    s = streamReducer(s, { type: 'failed', message: 'down' })
    expect(s).toMatchObject({ status: 'error', batchError: 'boom', connError: 'down' })
    s = streamReducer(s, { type: 'quotes', data: snapshot(1) })
    expect(s).toMatchObject({ batchError: null, connError: 'down' })
    s = streamReducer(s, { type: 'open' })
    expect(s).toMatchObject({ status: 'live', connError: null })
  })

  it('idle drops quotes but keeps market state', () => {
    let s = streamReducer(initialStreamState, { type: 'market', data: { US: { open: true }, KR: { open: false } } })
    s = streamReducer(s, { type: 'quotes', data: snapshot(1, quote('AAPL', 1)) })
    s = streamReducer(s, { type: 'idle' })
    expect(s.quotes).toEqual({})
    expect(s.market).not.toBeNull()
  })
})
