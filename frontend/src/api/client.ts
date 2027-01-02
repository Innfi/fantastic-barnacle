// Fetch wrappers for the backend's /api/* endpoints. Same origin in both dev
// (Vite proxy) and prod (embedded), so paths are relative.
import type { FXRate, InsightsResponse, Interval, QuotesResponse, Range, SearchResult, Series, Symbol } from '../types/stock'

/** Non-2xx response; message comes from the backend's {"error": "..."} body. */
export class ApiError extends Error {
  readonly status: number

  constructor(status: number, message: string) {
    super(message)
    this.name = 'ApiError'
    this.status = status
  }
}

async function getJSON<T>(path: string, signal?: AbortSignal): Promise<T> {
  const res = await fetch(path, { signal, headers: { Accept: 'application/json' } })
  if (!res.ok) {
    throw new ApiError(res.status, await errorMessage(res))
  }
  return (await res.json()) as T
}

async function errorMessage(res: Response): Promise<string> {
  try {
    const body: unknown = await res.json()
    if (body && typeof body === 'object' && 'error' in body && typeof body.error === 'string') {
      return body.error
    }
  } catch {
    // not JSON (e.g. proxy error page)
  }
  return `${res.status} ${res.statusText}`.trim()
}

export function streamURL(symbols: readonly Symbol[]): string {
  return `/api/stream?symbols=${symbolsParam(symbols)}`
}

export function getQuotes(symbols: readonly Symbol[], signal?: AbortSignal): Promise<QuotesResponse> {
  return getJSON(`/api/quotes?symbols=${symbolsParam(symbols)}`, signal)
}

export function getInsights(symbols: readonly Symbol[], signal?: AbortSignal): Promise<InsightsResponse> {
  return getJSON(`/api/insights?symbols=${symbolsParam(symbols)}`, signal)
}

/** USD/KRW exchange rate. */
export function getFX(signal?: AbortSignal): Promise<FXRate> {
  return getJSON('/api/fx', signal)
}

export function getHistory(
  symbol: Symbol,
  range: Range,
  interval: Interval,
  signal?: AbortSignal,
): Promise<Series> {
  const q = new URLSearchParams({ range, interval })
  return getJSON(`/api/history/${encodeURIComponent(symbol)}?${q}`, signal)
}

export async function search(query: string, signal?: AbortSignal): Promise<SearchResult[]> {
  const q = new URLSearchParams({ q: query })
  const body = await getJSON<{ results: SearchResult[] }>(`/api/search?${q}`, signal)
  return body.results
}

// Commas stay literal: the backend splits on them.
function symbolsParam(symbols: readonly Symbol[]): string {
  return symbols.map(encodeURIComponent).join(',')
}
