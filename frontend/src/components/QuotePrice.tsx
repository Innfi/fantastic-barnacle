import type { ReactNode } from 'react'
import { palette, toneClass, type Convention } from '../lib/colors'
import { formatChange, formatPercent, formatPrice } from '../lib/format'
import { displayCurrency, regionOf, type Quote } from '../types/stock'

const SIZES = {
  sm: { price: 'text-sm', change: 'text-xs' },
  md: { price: 'text-base', change: 'text-xs' },
  lg: { price: 'text-2xl', change: '' },
}

interface Props {
  quote: Quote
  convention: Convention
  size: keyof typeof SIZES
  /** Extra line below the change. */
  children?: ReactNode
}

/** Price above its coloured change. Spans only, so it can sit inside a button. */
export function QuotePrice({ quote, convention, size, children }: Props) {
  const cur = displayCurrency(quote.symbol, quote.currency)
  const tone = toneClass(palette(convention, regionOf(quote.symbol)), quote.change)
  const cls = SIZES[size]
  return (
    <span className="block text-right tabular-nums">
      <span className={`block ${cls.price}`}>{formatPrice(quote.price, cur)}</span>
      <span className={`block ${cls.change} ${tone}`}>
        {formatChange(quote.change, cur)} ({formatPercent(quote.changePercent)})
      </span>
      {children}
    </span>
  )
}
