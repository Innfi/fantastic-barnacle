import { CONVENTIONS, type Convention } from '../lib/colors'

export function ColorSetting({ value, onChange }: { value: Convention; onChange(c: Convention): void }) {
  return (
    <label className="flex items-center gap-1.5 text-xs text-slate-400">
      Colors
      <select
        value={value}
        onChange={(e) => onChange(e.target.value as Convention)}
        className="rounded border border-slate-700 bg-slate-900 px-1.5 py-0.5 text-slate-200 focus:border-sky-500 focus:outline-none"
      >
        {CONVENTIONS.map((c) => (
          <option key={c.value} value={c.value}>
            {c.label}
          </option>
        ))}
      </select>
    </label>
  )
}
