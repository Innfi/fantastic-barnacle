import { useCallback } from 'react'
import { loadPortfolio, PORTFOLIO_KEY, savePortfolio, upsertHolding, type Currency, type Goal, type Holding } from '../lib/portfolio'
import type { Symbol } from '../types/stock'
import { useStoredState } from './useStoredState'

/** Holdings, goal and display currency, persisted in localStorage and kept in sync across tabs. */
export function usePortfolio() {
  const [portfolio, setPortfolio] = useStoredState(PORTFOLIO_KEY, loadPortfolio, savePortfolio)

  const saveHolding = useCallback(
    (h: Holding) => setPortfolio((p) => ({ ...p, holdings: upsertHolding(p.holdings, h) })),
    [setPortfolio],
  )
  const removeHolding = useCallback(
    (sym: Symbol) => setPortfolio((p) => ({ ...p, holdings: p.holdings.filter((h) => h.symbol !== sym) })),
    [setPortfolio],
  )
  const setGoal = useCallback((goal: Goal | null) => setPortfolio((p) => ({ ...p, goal })), [setPortfolio])
  const setCurrency = useCallback((currency: Currency) => setPortfolio((p) => ({ ...p, currency })), [setPortfolio])

  return { portfolio, saveHolding, removeHolding, setGoal, setCurrency }
}

export type PortfolioState = ReturnType<typeof usePortfolio>
