package provider

import (
	"fmt"
	"slices"
	"time"
)

// Range is how far back history goes.
type Range string

const (
	Range1D Range = "1d"
	Range5D Range = "5d"
	Range1M Range = "1mo"
	Range6M Range = "6mo"
	Range1Y Range = "1y"
	Range5Y Range = "5y"
)

// Interval is the candle width.
type Interval string

const (
	Interval5m  Interval = "5m"
	Interval15m Interval = "15m"
	Interval1d  Interval = "1d"
	Interval1wk Interval = "1wk"
)

// allowed lists valid intervals per range; the first one is the default.
var allowed = map[Range][]Interval{
	Range1D: {Interval5m, Interval15m},
	Range5D: {Interval15m, Interval5m},
	Range1M: {Interval1d},
	Range6M: {Interval1d, Interval1wk},
	Range1Y: {Interval1d, Interval1wk},
	Range5Y: {Interval1wk},
}

// AllIntervals lists every interval the app uses.
var AllIntervals = []Interval{Interval5m, Interval15m, Interval1d, Interval1wk}

// ValidateRange checks the (range, interval) pair. An empty interval is
// replaced by the range's default.
func ValidateRange(rng Range, iv Interval) (Interval, error) {
	ivs, ok := allowed[rng]
	if !ok {
		return "", fmt.Errorf("%w: unknown range %q", ErrInvalidArgument, rng)
	}
	if iv == "" {
		return ivs[0], nil
	}
	if !slices.Contains(ivs, iv) {
		return "", fmt.Errorf("%w: interval %q not allowed for range %q (allowed: %v)", ErrInvalidArgument, iv, rng, ivs)
	}
	return iv, nil
}

// Duration returns the candle width.
func (iv Interval) Duration() time.Duration {
	switch iv {
	case Interval5m:
		return 5 * time.Minute
	case Interval15m:
		return 15 * time.Minute
	case Interval1d:
		return 24 * time.Hour
	case Interval1wk:
		return 7 * 24 * time.Hour
	}
	return 0
}

// Intraday reports whether candles are shorter than a day.
func (iv Interval) Intraday() bool { return iv.Duration() < 24*time.Hour }
