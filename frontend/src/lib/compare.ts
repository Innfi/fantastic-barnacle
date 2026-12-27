// Columns and sorting of the Compare table. React-free so it can be tested.
import type { Insight, Symbol } from '../types/stock'

export type MetricKey =
  | 'return1M'
  | 'return3M'
  | 'return6M'
  | 'return1Y'
  | 'excess6M'
  | 'excess1Y'
  | 'fromHigh52'
  | 'vsSma50'
  | 'vsSma200'
  | 'volatility'
  | 'maxDrawdown'

export interface Column {
  key: MetricKey
  label: string
  help: string
  /** Coloured as a gain or loss. Risk figures and distance from the high are not. */
  signed: boolean
  /** Direction of the first click, so the usually preferred end comes first. */
  first: Direction
}

const EXCESS_HELP = 'minus its market index (S&P 500 or KOSPI), in percentage points. Price only: the indices exclude dividends.'

export const COLUMNS: readonly Column[] = [
  { key: 'return1M', label: '1M', help: 'Return over 1 month, dividends included.', signed: true, first: 'desc' },
  { key: 'return3M', label: '3M', help: 'Return over 3 months, dividends included.', signed: true, first: 'desc' },
  { key: 'return6M', label: '6M', help: 'Return over 6 months, dividends included.', signed: true, first: 'desc' },
  { key: 'return1Y', label: '1Y', help: 'Return over 1 year, dividends included.', signed: true, first: 'desc' },
  { key: 'excess6M', label: '6M vs index', help: `6-month return ${EXCESS_HELP}`, signed: true, first: 'desc' },
  { key: 'excess1Y', label: '1Y vs index', help: `1-year return ${EXCESS_HELP}`, signed: true, first: 'desc' },
  { key: 'fromHigh52', label: 'From 52W high', help: 'Last close below the 52-week high.', signed: false, first: 'desc' },
  { key: 'vsSma50', label: 'vs 50D avg', help: 'Last close relative to its 50-day average.', signed: true, first: 'desc' },
  { key: 'vsSma200', label: 'vs 200D avg', help: 'Last close relative to its 200-day average.', signed: true, first: 'desc' },
  { key: 'volatility', label: 'Volatility', help: 'Annualized volatility of daily returns over the past year. Lower is steadier.', signed: false, first: 'asc' },
  { key: 'maxDrawdown', label: 'Max drawdown', help: 'Worst fall from a peak close within the past year.', signed: false, first: 'desc' },
]

export type Direction = 'asc' | 'desc'

export interface Sort {
  key: MetricKey
  dir: Direction
}

/** Next sort after clicking a column: its first direction, reversed, then watchlist order (null). */
export function nextSort(sort: Sort | null, column: Column): Sort | null {
  if (sort?.key !== column.key) return { key: column.key, dir: column.first }
  if (sort.dir !== column.first) return null
  return { key: column.key, dir: column.first === 'asc' ? 'desc' : 'asc' }
}

/** Symbols in sort order. Missing values go last in both directions; ties keep watchlist order. */
export function sortSymbols(
  symbols: readonly Symbol[],
  insights: Readonly<Record<Symbol, Insight>>,
  sort: Sort | null,
): Symbol[] {
  const out = [...symbols]
  if (!sort) return out
  const sign = sort.dir === 'asc' ? 1 : -1
  const value = (sym: Symbol): number | null => insights[sym]?.[sort.key] ?? null
  return out.sort((a, b) => {
    const x = value(a)
    const y = value(b)
    if (x === null || y === null) return (x === null ? 1 : 0) - (y === null ? 1 : 0)
    return sign * (x - y)
  })
}
