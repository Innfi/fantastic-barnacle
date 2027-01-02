import { useState, type FormEvent } from 'react'
import { formatPrice } from '../lib/format'
import { convert, parseAmount, type Currency, type Goal } from '../lib/portfolio'
import { Button, Field } from './Field'

interface Props {
  goal: Goal | null
  /** Portfolio value in currency; null while unknown. */
  value: number | null
  currency: Currency
  rate: number | null
  onChange(goal: Goal | null): void
}

/** Progress towards a target value. The goal keeps the currency it was set in. */
export function GoalBar({ goal, value, currency, rate, onChange }: Props) {
  const [editing, setEditing] = useState(false)
  if (editing) {
    return <GoalForm goal={goal} currency={goal?.currency ?? currency} onChange={onChange} onClose={() => setEditing(false)} />
  }
  if (!goal) {
    return (
      <div className="-ml-3">
        <Button onClick={() => setEditing(true)}>+ Set a goal</Button>
      </div>
    )
  }
  const reached = value === null ? null : convert(value, currency, goal.currency, rate)
  const percent = reached === null ? null : (reached / goal.amount) * 100
  // Floored, so 99.96% never reads as a goal reached.
  const shown = percent === null ? null : Math.floor(percent * 10) / 10
  const target = formatPrice(goal.amount, goal.currency)
  return (
    <div>
      <div className="flex flex-wrap items-center justify-between gap-x-4 text-sm tabular-nums">
        <span>
          {shown === null ? '—' : <span className="font-semibold">{shown}%</span>}
          <span className="text-slate-400"> of {target} goal</span>
        </span>
        <span className="flex items-center text-slate-400">
          {reached !== null &&
            (reached >= goal.amount ? 'Goal reached' : `${formatPrice(goal.amount - reached, goal.currency)} to go`)}
          <Button onClick={() => setEditing(true)} aria-label="Edit goal">
            Edit
          </Button>
        </span>
      </div>
      <div
        role="progressbar"
        aria-label={`Progress to ${target}`}
        aria-valuemin={0}
        aria-valuemax={100}
        aria-valuenow={shown === null ? undefined : Math.min(100, shown)}
        className="h-3 overflow-hidden rounded-full bg-slate-800"
      >
        <div className="h-full rounded-full bg-sky-500" style={{ width: `${Math.min(100, percent ?? 0)}%` }} />
      </div>
    </div>
  )
}

interface FormProps {
  goal: Goal | null
  currency: Currency
  onChange(goal: Goal | null): void
  onClose(): void
}

function GoalForm({ goal, currency, onChange, onClose }: FormProps) {
  const [text, setText] = useState(goal ? goal.amount.toLocaleString('en-US') : '')
  const [submitted, setSubmitted] = useState(false)
  const amount = parseAmount(text)
  const submit = (e: FormEvent) => {
    e.preventDefault()
    setSubmitted(true)
    if (amount === null) return
    onChange({ amount, currency })
    onClose()
  }
  return (
    <form onSubmit={submit} onKeyDown={(e) => e.key === 'Escape' && onClose()} className="flex flex-wrap items-end gap-2">
      <Field
        label={`Goal (${currency})`}
        inputMode="decimal"
        autoFocus
        placeholder={currency === 'KRW' ? '100,000,000' : '100,000'}
        value={text}
        onChange={(e) => setText(e.target.value)}
        error={submitted && amount === null ? 'Enter a number above 0' : null}
      />
      <Button type="submit" kind="primary">
        Save
      </Button>
      <Button onClick={onClose}>Cancel</Button>
      {goal && (
        <Button
          kind="danger"
          onClick={() => {
            onChange(null)
            onClose()
          }}
        >
          Remove goal
        </Button>
      )}
    </form>
  )
}
