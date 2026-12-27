// Package analysis computes comparison metrics from daily candles. It is pure:
// no I/O and no clock, so a screener can reuse it on stored data.
package analysis

import (
	"math"
	"time"

	"github.com/Innfi/fantastic-barnacle/backend/internal/provider"
)

const (
	tradingDays = 252 // per year, to annualize volatility
	// minReturns is the fewest daily returns that give a usable volatility or
	// drawdown (about a quarter).
	minReturns = 60
	// startSlack accepts a first bar slightly after the lookback target: a
	// one-year request starts at the first session after "a year ago".
	startSlack = 7 * 24 * time.Hour
	// daySlack compares bars by day: the session open moves in UTC with DST,
	// and an in-progress bar is stamped at the last trade.
	daySlack = 12 * time.Hour
)

// Metrics describes about one year of daily bars. Values are percentages;
// nil means there is not enough history.
type Metrics struct {
	// Total returns (dividends included when Adjusted) over calendar months.
	Return1M *float64 `json:"return1M"`
	Return3M *float64 `json:"return3M"`
	Return6M *float64 `json:"return6M"`
	Return1Y *float64 `json:"return1Y"`
	// Price return minus the benchmark's, in percentage points. Dividends are
	// left out on both sides because the benchmark indices exclude them.
	Excess6M *float64 `json:"excess6M"`
	Excess1Y *float64 `json:"excess1Y"`
	// Annualized standard deviation of daily returns.
	Volatility *float64 `json:"volatility"`
	// Worst fall from a previous peak close; zero or negative.
	MaxDrawdown *float64 `json:"maxDrawdown"`
	// Last close relative to the 52-week intraday high; zero or negative.
	FromHigh52 *float64 `json:"fromHigh52"`
	// Last close relative to its simple moving averages.
	VsSMA50  *float64 `json:"vsSma50"`
	VsSMA200 *float64 `json:"vsSma200"`
	// Adjusted is false when the source lacks dividend-adjusted closes, so the
	// returns are price only.
	Adjusted bool `json:"adjusted"`
	// LastBar is the start of the newest bar, unix seconds.
	LastBar int64 `json:"lastBar"`
}

// Compute derives metrics from ascending daily bars. benchmark may be nil, in
// which case the excess returns are nil.
func Compute(bars, benchmark []provider.Candle) Metrics {
	if len(bars) == 0 {
		return Metrics{}
	}
	last := bars[len(bars)-1]
	total, adjusted := totalReturnCloses(bars)
	price := closes(bars)

	return Metrics{
		Return1M:    percent(periodReturn(bars, total, last.Time, 1)),
		Return3M:    percent(periodReturn(bars, total, last.Time, 3)),
		Return6M:    percent(periodReturn(bars, total, last.Time, 6)),
		Return1Y:    percent(periodReturn(bars, total, last.Time, 12)),
		Excess6M:    percent(excess(bars, benchmark, 6)),
		Excess1Y:    percent(excess(bars, benchmark, 12)),
		Volatility:  percent(volatility(total)),
		MaxDrawdown: percent(maxDrawdown(total)),
		FromHigh52:  percent(fromHigh(bars)),
		VsSMA50:     percent(vsSMA(price, 50)),
		VsSMA200:    percent(vsSMA(price, 200)),
		Adjusted:    adjusted,
		LastBar:     last.Time,
	}
}

func closes(bars []provider.Candle) []float64 {
	out := make([]float64, len(bars))
	for i, b := range bars {
		out[i] = b.Close
	}
	return out
}

// totalReturnCloses returns the adjusted closes, or plain closes when any bar
// lacks one: mixing the two would create false jumps.
func totalReturnCloses(bars []provider.Candle) ([]float64, bool) {
	out := make([]float64, len(bars))
	for i, b := range bars {
		if b.AdjClose <= 0 {
			return closes(bars), false
		}
		out[i] = b.AdjClose
	}
	return out, true
}

// periodReturn is the return over the given calendar months ending at the last
// bar on or before end's day. values run parallel to bars.
func periodReturn(bars []provider.Candle, values []float64, end int64, months int) (float64, bool) {
	to := lastOnOrBefore(bars, end)
	if to < 0 {
		return 0, false
	}
	target := monthsBefore(end, months)
	from := lastOnOrBefore(bars, target)
	if from < 0 {
		if bars[0].Time > target+int64(startSlack.Seconds()) {
			return 0, false
		}
		from = 0
	}
	if from >= to || values[from] <= 0 {
		return 0, false
	}
	return values[to]/values[from] - 1, true
}

// lastOnOrBefore returns the index of the last bar on or before t's day, or -1.
func lastOnOrBefore(bars []provider.Candle, t int64) int {
	limit := t + int64(daySlack.Seconds())
	for i := len(bars) - 1; i >= 0; i-- {
		if bars[i].Time <= limit {
			return i
		}
	}
	return -1
}

// monthsBefore steps back whole calendar months, clamping to the month's last
// day (March 31 minus one month is February 28, not March 3).
func monthsBefore(unix int64, months int) int64 {
	t := time.Unix(unix, 0).UTC()
	r := t.AddDate(0, -months, 0)
	if r.Day() != t.Day() {
		r = r.AddDate(0, 0, -r.Day())
	}
	return r.Unix()
}

// excess measures both returns up to the same day, so a halted or stale symbol
// is not compared with a newer benchmark.
func excess(bars, benchmark []provider.Candle, months int) (float64, bool) {
	end := bars[len(bars)-1].Time
	own, ok := periodReturn(bars, closes(bars), end, months)
	if !ok {
		return 0, false
	}
	ref, ok := periodReturn(benchmark, closes(benchmark), end, months)
	return own - ref, ok
}

func volatility(values []float64) (float64, bool) {
	n := len(values) - 1
	if n < minReturns {
		return 0, false
	}
	rets := make([]float64, n)
	var mean float64
	for i := range rets {
		rets[i] = math.Log(values[i+1] / values[i])
		mean += rets[i] / float64(n)
	}
	var sum float64
	for _, r := range rets {
		sum += (r - mean) * (r - mean)
	}
	return math.Sqrt(sum/float64(n-1)) * math.Sqrt(tradingDays), true
}

func maxDrawdown(values []float64) (float64, bool) {
	if len(values)-1 < minReturns {
		return 0, false
	}
	peak, worst := values[0], 0.0
	for _, v := range values {
		peak = math.Max(peak, v)
		worst = math.Min(worst, v/peak-1)
	}
	return worst, true
}

func fromHigh(bars []provider.Candle) (float64, bool) {
	var high float64
	for _, b := range bars {
		high = math.Max(high, b.High)
	}
	if high <= 0 {
		return 0, false
	}
	return bars[len(bars)-1].Close/high - 1, true
}

func vsSMA(values []float64, n int) (float64, bool) {
	if len(values) < n {
		return 0, false
	}
	var sum float64
	for _, v := range values[len(values)-n:] {
		sum += v
	}
	if sum <= 0 {
		return 0, false
	}
	return values[len(values)-1]/(sum/float64(n)) - 1, true
}

// percent converts a fraction to a percentage with two decimals; !ok or a
// non-finite value (which JSON can't encode) becomes nil.
func percent(v float64, ok bool) *float64 {
	if !ok || math.IsNaN(v) || math.IsInf(v, 0) {
		return nil
	}
	p := math.Round(v*10000) / 100
	if p == 0 {
		p = 0 // drop the sign of -0
	}
	return &p
}
