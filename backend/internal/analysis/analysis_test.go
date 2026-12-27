package analysis

import (
	"math"
	"testing"
	"time"

	"github.com/Innfi/fantastic-barnacle/backend/internal/provider"
)

func day(s string) int64 {
	t, err := time.Parse(time.DateOnly, s)
	if err != nil {
		panic(err)
	}
	return t.Add(14*time.Hour + 30*time.Minute).Unix()
}

func bar(date string, price, adj float64) provider.Candle {
	return provider.Candle{Time: day(date), Open: price, High: price, Low: price, Close: price, AdjClose: adj}
}

// daily makes consecutive daily bars, adjusted close equal to close.
func daily(prices ...float64) []provider.Candle {
	out := make([]provider.Candle, len(prices))
	for i, p := range prices {
		out[i] = provider.Candle{Time: day("2026-01-01") + int64(i)*86_400, Open: p, High: p, Low: p, Close: p, AdjClose: p}
	}
	return out
}

func repeat(n int, f func(i int) float64) []float64 {
	out := make([]float64, n)
	for i := range out {
		out[i] = f(i)
	}
	return out
}

func check(t *testing.T, name string, got *float64, want float64) {
	t.Helper()
	if got == nil {
		t.Errorf("%s = nil, want %v", name, want)
	} else if math.Abs(*got-want) > 1e-9 {
		t.Errorf("%s = %v, want %v", name, *got, want)
	}
}

func checkNil(t *testing.T, name string, got *float64) {
	t.Helper()
	if got != nil {
		t.Errorf("%s = %v, want nil", name, *got)
	}
}

func TestReturnsUseAdjustedCloseAndExcessUsesPrice(t *testing.T) {
	bars := []provider.Candle{
		bar("2025-12-26", 100, 95), // first session after "a year ago" (12-24)
		bar("2026-06-24", 110, 108),
		bar("2026-09-24", 125, 124),
		bar("2026-11-24", 160, 160),
		bar("2026-12-24", 120, 120),
	}
	bench := []provider.Candle{
		bar("2025-12-26", 1000, 1000),
		bar("2026-06-24", 1100, 1100),
		bar("2026-12-24", 1210, 1210),
		bar("2026-12-28", 9999, 9999), // newer than the symbol's last bar: ignored
	}
	m := Compute(bars, bench)
	check(t, "1M", m.Return1M, -25)
	check(t, "3M", m.Return3M, -3.23)        // 120/124
	check(t, "6M", m.Return6M, 11.11)        // 120/108
	check(t, "1Y", m.Return1Y, 26.32)        // 120/95
	check(t, "excess 6M", m.Excess6M, -0.91) // 9.09 - 10
	check(t, "excess 1Y", m.Excess1Y, -1)    // 20 - 21
	check(t, "from high", m.FromHigh52, -25)
	if !m.Adjusted || m.LastBar != day("2026-12-24") {
		t.Errorf("adjusted %v, last bar %d", m.Adjusted, m.LastBar)
	}
}

func TestMissingAdjustedCloseFallsBackForWholeSeries(t *testing.T) {
	m := Compute([]provider.Candle{bar("2026-11-24", 100, 50), bar("2026-12-24", 110, 0)}, nil)
	check(t, "1M", m.Return1M, 10)
	if m.Adjusted {
		t.Error("Adjusted = true")
	}
}

func TestShortHistoryIsNil(t *testing.T) {
	m := Compute(daily(repeat(45, func(i int) float64 { return 100 + float64(i) })...), nil)
	if m.Return1M == nil || m.FromHigh52 == nil {
		t.Error("45 days should give a 1M return and distance from high")
	}
	checkNil(t, "3M", m.Return3M)
	checkNil(t, "1Y", m.Return1Y)
	checkNil(t, "excess 6M", m.Excess6M)
	checkNil(t, "volatility", m.Volatility)
	checkNil(t, "drawdown", m.MaxDrawdown)
	checkNil(t, "SMA50", m.VsSMA50)

	if m := Compute(nil, nil); m.Return1M != nil || m.LastBar != 0 {
		t.Errorf("empty series = %+v", m)
	}
}

func TestVolatility(t *testing.T) {
	// Alternating +1% / back: log returns ±ln(1.01), mean 0 over 60 returns.
	m := Compute(daily(repeat(61, func(i int) float64 { return 100 + float64(i%2) })...), nil)
	want := math.Log(1.01) * math.Sqrt(60.0/59) * math.Sqrt(252) * 100
	check(t, "volatility", m.Volatility, math.Round(want*100)/100)
}

func TestMaxDrawdownUsesPrecedingPeak(t *testing.T) {
	// Low 50 comes first, so the worst fall is 200 → 120, not 200 vs 50.
	prices := append([]float64{50, 200, 120, 210}, repeat(60, func(int) float64 { return 189 })...)
	check(t, "drawdown", Compute(daily(prices...), nil).MaxDrawdown, -40)
}

func TestMovingAverages(t *testing.T) {
	prices := repeat(200, func(i int) float64 {
		if i < 150 {
			return 100
		}
		return 200
	})
	m := Compute(daily(prices...), nil)
	check(t, "SMA50", m.VsSMA50, 0)
	check(t, "SMA200", m.VsSMA200, 60) // 200 vs 125
	checkNil(t, "SMA200 with 199 bars", Compute(daily(prices[1:]...), nil).VsSMA200)
}

func TestMonthsBefore(t *testing.T) {
	for _, tc := range []struct {
		from   string
		months int
		want   string
	}{
		{"2026-12-24", 12, "2025-12-24"},
		{"2026-03-31", 1, "2026-02-28"},
		{"2026-01-15", 3, "2025-10-15"},
	} {
		if got := monthsBefore(day(tc.from), tc.months); got != day(tc.want) {
			t.Errorf("%s - %d months = %s, want %s", tc.from, tc.months, time.Unix(got, 0).UTC(), tc.want)
		}
	}
}

func TestSameDayMatchesAcrossDST(t *testing.T) {
	// Summer sessions open an hour earlier in UTC than winter ones.
	start, prev := bar("2026-01-15", 100, 100), bar("2026-01-14", 50, 50)
	end := bar("2026-07-15", 110, 110)
	end.Time -= 3600
	check(t, "6M", Compute([]provider.Candle{prev, start, end}, nil).Return6M, 10)
}
