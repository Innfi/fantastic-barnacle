/** Marks a quote served from cache because the data source is unavailable. */
export function StaleDot() {
  return (
    <span
      role="img"
      title="Data source unavailable; showing the last cached quote"
      className="inline-block size-1.5 rounded-full bg-amber-400"
      aria-label="stale"
    />
  )
}
