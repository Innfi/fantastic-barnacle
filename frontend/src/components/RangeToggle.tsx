import { RANGES, type RangeLabel } from '../types/stock'

export function RangeToggle({ value, onChange }: { value: RangeLabel; onChange(r: RangeLabel): void }) {
  return (
    <div role="group" aria-label="Chart range" className="inline-flex rounded-md border border-slate-700 p-0.5 text-xs">
      {RANGES.map(({ label }) => (
        <button
          key={label}
          type="button"
          aria-pressed={label === value}
          onClick={() => onChange(label)}
          className={`rounded px-2.5 py-1 font-medium tabular-nums focus:outline-none focus-visible:ring-2 focus-visible:ring-sky-500 ${
            label === value ? 'bg-slate-700 text-slate-100' : 'text-slate-400 hover:text-slate-200'
          }`}
        >
          {label}
        </button>
      ))}
    </div>
  )
}
