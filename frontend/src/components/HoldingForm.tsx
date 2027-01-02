import { useState, type FormEvent } from 'react'
import { currencyOf, parseAmount, type Holding } from '../lib/portfolio'
import type { Symbol } from '../types/stock'
import { Button, Field } from './Field'

interface Props {
  symbol: Symbol
  /** Set when editing. */
  holding?: Holding
  onSave(h: Holding): void
  onDelete(sym: Symbol): void
  onClose(): void
}

const AMOUNT_ERROR = 'Enter a number above 0, e.g. 1,234.5'

/** Shares, average cost and buy date of one holding. Remount (key) per symbol. */
export function HoldingForm({ symbol, holding, onSave, onDelete, onClose }: Props) {
  const [shares, setShares] = useState(holding ? String(holding.shares) : '')
  const [cost, setCost] = useState(holding ? String(holding.avgCost) : '')
  const [buyDate, setBuyDate] = useState(holding?.buyDate ?? '')
  const [submitted, setSubmitted] = useState(false)
  const sharesValue = parseAmount(shares)
  const costValue = parseAmount(cost)

  const submit = (e: FormEvent) => {
    e.preventDefault()
    setSubmitted(true)
    if (sharesValue === null || costValue === null) return
    onSave({ symbol, shares: sharesValue, avgCost: costValue, ...(buyDate && { buyDate }) })
    onClose()
  }

  return (
    <form
      onSubmit={submit}
      onKeyDown={(e) => e.key === 'Escape' && onClose()}
      aria-label={`${holding ? 'Edit' : 'Add'} ${symbol}`}
      className="rounded-md border border-slate-700 p-4"
    >
      <p className="mb-3 text-sm">
        {holding ? 'Edit' : 'Add'} <span className="font-mono font-medium">{symbol}</span>
      </p>
      <div className="flex flex-wrap items-start gap-3">
        <Field
          label="Shares"
          inputMode="decimal"
          autoFocus
          value={shares}
          onChange={(e) => setShares(e.target.value)}
          error={submitted && sharesValue === null ? AMOUNT_ERROR : null}
        />
        <Field
          label={`Average cost per share (${currencyOf(symbol)})`}
          inputMode="decimal"
          value={cost}
          onChange={(e) => setCost(e.target.value)}
          error={submitted && costValue === null ? AMOUNT_ERROR : null}
        />
        <Field label="Bought on (optional)" type="date" value={buyDate} onChange={(e) => setBuyDate(e.target.value)} />
      </div>
      <div className="mt-3 flex gap-2">
        <Button type="submit" kind="primary">
          Save
        </Button>
        <Button onClick={onClose}>Cancel</Button>
        {holding && (
          <span className="ml-auto">
            <Button
              kind="danger"
              onClick={() => {
                onDelete(symbol)
                onClose()
              }}
            >
              Delete holding
            </Button>
          </span>
        )}
      </div>
    </form>
  )
}
