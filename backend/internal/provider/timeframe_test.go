package provider

import (
	"errors"
	"testing"
)

func TestValidateRange(t *testing.T) {
	ok := []struct {
		rng  Range
		iv   Interval
		want Interval
	}{
		{Range1D, "", Interval5m},
		{Range5D, "", Interval15m},
		{Range1M, "", Interval1d},
		{Range6M, "", Interval1d},
		{Range1Y, "", Interval1d},
		{Range5Y, "", Interval1wk},
		{Range1D, Interval15m, Interval15m},
		{Range1Y, Interval1wk, Interval1wk},
	}
	for _, tc := range ok {
		got, err := ValidateRange(tc.rng, tc.iv)
		if err != nil || got != tc.want {
			t.Errorf("ValidateRange(%s, %q) = %s, %v; want %s", tc.rng, tc.iv, got, err, tc.want)
		}
	}

	bad := []struct {
		rng Range
		iv  Interval
	}{
		{"2y", ""}, {"", ""}, {Range5Y, Interval5m}, {Range1M, Interval15m}, {Range1D, "1h"},
	}
	for _, tc := range bad {
		if _, err := ValidateRange(tc.rng, tc.iv); !errors.Is(err, ErrInvalidArgument) {
			t.Errorf("ValidateRange(%q, %q) err = %v; want ErrInvalidArgument", tc.rng, tc.iv, err)
		}
	}
}

func TestEveryAllowedIntervalIsKnown(t *testing.T) {
	for rng, ivs := range allowed {
		for _, iv := range ivs {
			if iv.Duration() == 0 {
				t.Errorf("range %s: interval %s has no duration", rng, iv)
			}
		}
	}
}
