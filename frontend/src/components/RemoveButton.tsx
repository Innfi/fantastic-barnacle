import type { Symbol } from '../types/stock'

/** × shown on hover or focus; the parent needs Tailwind's `group` class. */
export function RemoveButton({ symbol, onRemove }: { symbol: Symbol; onRemove(sym: Symbol): void }) {
  return (
    <button
      type="button"
      onClick={() => onRemove(symbol)}
      aria-label={`Remove ${symbol}`}
      title={`Remove ${symbol}`}
      className="rounded px-2 py-1 text-slate-500 opacity-0 group-hover:opacity-100 hover:text-rose-400 focus:opacity-100 focus:outline-none focus-visible:ring-2 focus-visible:ring-sky-500"
    >
      ×
    </button>
  )
}
