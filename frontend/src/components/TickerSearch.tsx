import { useEffect, useId, useRef, useState, type KeyboardEvent } from 'react'
import { search } from '../api/client'
import { useDebouncedValue } from '../hooks/useDebouncedValue'
import { MAX_SYMBOLS } from '../lib/watchlist'
import { isBareKRCode, parseSymbol } from '../lib/symbol'
import { isIndex, type SearchResult, type Symbol } from '../types/stock'

const TYPE_LABEL: Record<string, string> = { ETF: ' · ETF', INDEX: ' · Index' }

interface Props {
  onAdd(sym: Symbol): void
  has(sym: Symbol): boolean
  full: boolean
  placeholder?: string
  /** Leave out indices, which can be watched but not owned. */
  tradableOnly?: boolean
}

type Results =
  | { query: string; state: 'ok'; items: SearchResult[] }
  | { query: string; state: 'error'; message: string }

/** Search box: ticker, English name, or 6-digit Korean code (resolved to .KS/.KQ). */
export function TickerSearch({
  onAdd,
  has,
  full,
  placeholder = 'Add symbol: AAPL, apple, 005930',
  tradableOnly = false,
}: Props) {
  const [query, setQuery] = useState('')
  const [results, setResults] = useState<Results | null>(null)
  const [active, setActive] = useState(0)
  const [open, setOpen] = useState(false)
  const debounced = useDebouncedValue(query.trim(), 250)
  const listId = useId()
  const inputRef = useRef<HTMLInputElement>(null)
  // Text for which Enter was pressed before its results arrived; resolved when
  // they land. Without this, Enter on "kospi" or "vix" while the previous
  // results are still shown would add them as (nonexistent) US tickers.
  const pendingEnter = useRef<string | null>(null)
  const resolveEnter = useRef<(items: SearchResult[], text: string) => void>(() => {})

  useEffect(() => {
    if (!debounced) return
    const ctl = new AbortController()
    const settle = (items: SearchResult[]) => {
      if (pendingEnter.current === debounced) {
        pendingEnter.current = null
        resolveEnter.current(items, debounced)
      }
    }
    search(debounced, ctl.signal).then(
      (found) => {
        const items = tradableOnly ? found.filter((r) => !isIndex(r.symbol)) : found
        setResults({ query: debounced, state: 'ok', items })
        setActive(0)
        settle(items)
      },
      (err: unknown) => {
        if (!ctl.signal.aborted) {
          setResults({ query: debounced, state: 'error', message: err instanceof Error ? err.message : String(err) })
          settle([])
        }
      },
    )
    return () => ctl.abort()
  }, [debounced, tradableOnly])

  const typed = query.trim()
  // results belong to the last finished search; until the one for what's typed
  // now lands, keep showing the previous items rather than flickering.
  const current = results !== null && results.query === typed
  const loading = typed !== '' && !current
  const items = typed && results?.state === 'ok' ? results.items : []
  const parse = (text: string) => {
    const sym = parseSymbol(text)
    return sym && tradableOnly && isIndex(sym) ? null : sym
  }
  const direct = parse(query) // canonical symbol typed directly

  const add = (sym: Symbol) => {
    if (full || has(sym)) return
    onAdd(sym)
    setQuery('')
    inputRef.current?.focus()
  }

  // Enter picks the highlighted result, else a canonical symbol typed directly.
  const enterWith = (list: SearchResult[], index: number, text: string) => {
    const pick = list[index] ?? list[0]
    const sym = pick?.symbol ?? parse(text)
    if (sym) add(sym)
  }
  useEffect(() => {
    resolveEnter.current = (list, text) => enterWith(list, 0, text)
  })

  const onKeyDown = (e: KeyboardEvent<HTMLInputElement>) => {
    switch (e.key) {
      case 'ArrowDown':
        e.preventDefault()
        setOpen(true)
        setActive((i) => Math.min(i + 1, items.length - 1))
        break
      case 'ArrowUp':
        e.preventDefault()
        setActive((i) => Math.max(i - 1, 0))
        break
      case 'Enter': {
        e.preventDefault()
        if (!typed) break
        // Results on screen may belong to an earlier query: only use them if
        // they match what's typed, otherwise act once the right ones arrive.
        if (current) enterWith(items, active, typed)
        else pendingEnter.current = typed
        break
      }
      case 'Escape':
        if (open && query) setOpen(false)
        else setQuery('')
        break
    }
  }

  const showPanel = open && typed !== ''

  return (
    <div className="relative">
      <input
        ref={inputRef}
        type="search"
        value={query}
        disabled={full}
        onChange={(e) => {
          pendingEnter.current = null
          setQuery(e.target.value)
          setOpen(true)
        }}
        onFocus={() => setOpen(true)}
        onBlur={() => setOpen(false)}
        onKeyDown={onKeyDown}
        placeholder={full ? `List full (${MAX_SYMBOLS})` : placeholder}
        role="combobox"
        aria-expanded={showPanel}
        aria-controls={listId}
        aria-activedescendant={showPanel && items[active] ? `${listId}-${active}` : undefined}
        autoComplete="off"
        spellCheck={false}
        className="w-full rounded-md border border-slate-700 bg-slate-900 px-3 py-2 text-sm placeholder:text-slate-500 focus:border-sky-500 focus:outline-none disabled:opacity-50"
      />
      {showPanel && (
        <div
          className="absolute z-10 mt-1 w-full overflow-hidden rounded-md border border-slate-700 bg-slate-900 shadow-lg"
          // Keep focus in the input so clicks on results register before blur.
          onMouseDown={(e) => e.preventDefault()}
        >
          {loading && items.length === 0 && <p className="px-3 py-2 text-sm text-slate-400">Searching…</p>}
          {current && results.state === 'error' && (
            <p className="px-3 py-2 text-sm text-rose-400">{results.message}</p>
          )}
          {current && results.state === 'ok' && items.length === 0 && (
            <EmptyHint query={results.query} direct={direct} onAdd={add} has={has} />
          )}
          {items.length > 0 && (
            <ul id={listId} role="listbox" className="max-h-80 overflow-y-auto">
              {items.map((r, i) => {
                const added = has(r.symbol)
                return (
                  <li
                    key={r.symbol}
                    id={`${listId}-${i}`}
                    role="option"
                    aria-selected={i === active}
                    aria-disabled={added}
                    onMouseEnter={() => setActive(i)}
                    onClick={() => add(r.symbol)}
                    className={`flex cursor-pointer items-center gap-3 px-3 py-2 text-sm ${
                      i === active ? 'bg-slate-800' : ''
                    } ${added ? 'cursor-default opacity-50' : ''}`}
                  >
                    <span className="w-24 shrink-0 font-mono">{r.symbol}</span>
                    <span className="min-w-0 flex-1 truncate">{r.name}</span>
                    <span className="shrink-0 text-xs text-slate-500">
                      {added ? 'added' : `${r.exchange}${TYPE_LABEL[r.type] ?? ''}`}
                    </span>
                  </li>
                )
              })}
            </ul>
          )}
        </div>
      )}
    </div>
  )
}

function EmptyHint({
  query,
  direct,
  onAdd,
  has,
}: {
  query: string
  direct: Symbol | null
  onAdd(sym: Symbol): void
  has(sym: Symbol): boolean
}) {
  // Yahoo search rejects non-Latin queries; the backend maps that to no results.
  // eslint-disable-next-line no-control-regex
  const nonLatin = /[^\x00-\x7f]/.test(query)
  return (
    <div className="space-y-1 px-3 py-2 text-sm text-slate-400">
      <p>
        {nonLatin
          ? 'Korean names are not searchable. Enter the 6-digit code instead (e.g. 005930).'
          : isBareKRCode(query)
            ? `No KOSPI/KOSDAQ listing found for ${query}.`
            : 'No matches.'}
      </p>
      {direct && !has(direct) && (
        <button type="button" onClick={() => onAdd(direct)} className="text-sky-400 hover:underline">
          Add {direct} anyway
        </button>
      )}
    </div>
  )
}
