// /api/stream client: a pure reducer for stream state plus openQuoteStream,
// which wires an EventSource to it. Kept free of React so it can be tested
// with a fake EventSource; hooks/useQuoteStream.ts is the thin React wrapper.
import { getQuotes, streamURL } from '../api/client'
import type { MarketSnapshot, Quote, QuotesResponse, StreamError, Symbol } from '../types/stock'

export type StreamStatus =
  | 'idle' // nothing subscribed
  | 'connecting' // first connect, or a manual retry in flight
  | 'live'
  | 'reconnecting' // browser auto-reconnect after a dropped connection
  | 'paused' // tab hidden
  | 'error' // connection refused; retrying with backoff

export interface StreamState {
  status: StreamStatus
  quotes: Record<Symbol, Quote>
  /** Per-symbol errors from the last snapshot (e.g. "symbol not found"). */
  errors: Record<Symbol, string>
  market: MarketSnapshot | null
  /** Server time of the last snapshot, unix seconds. */
  asOf: number | null
  /** Whole batch failed upstream (SSE `error` event); cleared by the next snapshot. */
  batchError: string | null
  /** Why the connection is down; cleared when it opens. */
  connError: string | null
}

export const initialStreamState: StreamState = {
  status: 'idle',
  quotes: {},
  errors: {},
  market: null,
  asOf: null,
  batchError: null,
  connError: null,
}

export type StreamAction =
  | { type: 'connecting' }
  | { type: 'open' }
  | { type: 'quotes'; data: QuotesResponse }
  | { type: 'market'; data: MarketSnapshot }
  | { type: 'batchError'; message: string }
  | { type: 'reconnecting' }
  | { type: 'failed'; message: string }
  | { type: 'paused' }
  | { type: 'idle' }

export function streamReducer(s: StreamState, a: StreamAction): StreamState {
  switch (a.type) {
    case 'connecting':
      return { ...s, status: 'connecting' }
    case 'open':
      return { ...s, status: 'live', connError: null }
    case 'quotes':
      // A snapshot covers every subscribed symbol, so it replaces the maps.
      // Last values otherwise survive reconnects and pauses.
      return {
        ...s,
        quotes: Object.fromEntries(a.data.quotes.map((q) => [q.symbol, q])),
        errors: a.data.errors ?? {},
        asOf: a.data.asOf,
        batchError: null,
      }
    case 'market':
      return { ...s, market: a.data }
    case 'batchError':
      return { ...s, batchError: a.message }
    case 'reconnecting':
      return { ...s, status: 'reconnecting' }
    case 'failed':
      return { ...s, status: 'error', connError: a.message }
    case 'paused':
      return { ...s, status: 'paused' }
    case 'idle':
      return { ...initialStreamState, market: s.market }
  }
}

/** The subset of EventSource used here; tests supply a fake. */
export interface EventSourceLike {
  readonly readyState: number
  addEventListener(type: string, listener: (e: Event) => void): void
  close(): void
}

export interface StreamDeps {
  createEventSource(url: string): EventSourceLike
  fetchQuotes(symbols: readonly Symbol[], signal: AbortSignal): Promise<QuotesResponse>
  setTimeout(fn: () => void, ms: number): unknown
  clearTimeout(handle: unknown): void
}

const defaultDeps: StreamDeps = {
  createEventSource: (url) => new EventSource(url),
  fetchQuotes: getQuotes,
  setTimeout: (fn, ms) => setTimeout(fn, ms),
  clearTimeout: (h) => clearTimeout(h as ReturnType<typeof setTimeout>),
}

// EventSource.readyState values (constants not needed from the global).
const CONNECTING = 0

export const RETRY_MIN_MS = 5_000
export const RETRY_MAX_MS = 60_000

/**
 * Opens /api/stream for symbols and dispatches state changes. Returns a
 * function that closes the stream and cancels pending retries.
 *
 * Dropped connections are retried by the browser (`retry: 5000` from the
 * server). A refused connection (non-200, e.g. backend down behind the Vite
 * proxy) makes the browser give up; then this retries with backoff and
 * meanwhile tries a one-shot /api/quotes to show data and the reason.
 */
export function openQuoteStream(
  symbols: readonly Symbol[],
  dispatch: (a: StreamAction) => void,
  deps: StreamDeps = defaultDeps,
): () => void {
  let closed = false
  let es: EventSourceLike | null = null
  let timer: unknown
  let delay = RETRY_MIN_MS
  const ctl = new AbortController()

  const emit = (a: StreamAction) => {
    if (!closed) dispatch(a)
  }

  const connect = () => {
    emit({ type: 'connecting' })
    const src = deps.createEventSource(streamURL(symbols))
    es = src

    src.addEventListener('open', () => {
      delay = RETRY_MIN_MS
      emit({ type: 'open' })
    })
    src.addEventListener('quotes', (e) => {
      const data = parseData<QuotesResponse>(e)
      if (data) emit({ type: 'quotes', data })
    })
    src.addEventListener('market', (e) => {
      const data = parseData<MarketSnapshot>(e)
      if (data) emit({ type: 'market', data })
    })
    src.addEventListener('error', (e) => {
      if (closed || es !== src) return
      // The server's `event: error` and the connection's own error event
      // share this listener; only the former carries data.
      if (hasData(e)) {
        emit({ type: 'batchError', message: parseData<StreamError>(e)?.message ?? 'data source error' })
        return
      }
      if (src.readyState === CONNECTING) {
        emit({ type: 'reconnecting' })
        return
      }
      // CLOSED: the browser won't retry. Do it ourselves.
      src.close()
      es = null
      const wait = delay
      delay = Math.min(delay * 2, RETRY_MAX_MS)
      const retryNote = `retrying in ${Math.round(wait / 1000)}s`
      emit({ type: 'failed', message: `Live updates disconnected; ${retryNote}` })
      deps.fetchQuotes(symbols, ctl.signal).then(
        (data) => emit({ type: 'quotes', data }),
        (err: unknown) => {
          if (!ctl.signal.aborted) {
            emit({ type: 'failed', message: `${err instanceof Error ? err.message : String(err)}; ${retryNote}` })
          }
        },
      )
      timer = deps.setTimeout(connect, wait)
    })
  }

  connect()

  return () => {
    closed = true
    ctl.abort()
    deps.clearTimeout(timer)
    es?.close()
    es = null
  }
}

function hasData(e: Event): e is MessageEvent<string> {
  return 'data' in e && typeof (e as MessageEvent).data === 'string'
}

function parseData<T>(e: Event): T | null {
  if (!hasData(e)) return null
  try {
    return JSON.parse(e.data) as T
  } catch {
    return null
  }
}
