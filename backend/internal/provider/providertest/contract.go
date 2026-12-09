// Package providertest is the contract suite every data source must pass.
// Run it from the source's own tests, against fixtures (no live network).
package providertest

import (
	"context"
	"errors"
	"testing"

	"github.com/Innfi/fantastic-barnacle/backend/internal/provider"
)

// Fixture tells the suite which symbols the source under test knows.
type Fixture struct {
	// Known has at least one symbol per supported market. Known[0] is used for history.
	Known []provider.Symbol
	// Unknown is well-formed, in a supported market, but doesn't exist.
	Unknown provider.Symbol
	// Unsupported, if set, is in a market the source doesn't declare.
	Unsupported *provider.Symbol
	// SearchQuery must return SearchExpect among its results (when Capabilities.Search).
	SearchQuery  string
	SearchExpect provider.Symbol
	// BareKRCode, if set, must resolve to BareKRExpect via Search (e.g. "005930" → 005930.KS).
	BareKRCode   string
	BareKRExpect provider.Symbol
}

// Run executes the contract suite.
func Run(t *testing.T, p provider.Provider, fx Fixture) {
	t.Helper()
	ctx := context.Background()
	caps := p.Capabilities()

	if len(fx.Known) == 0 {
		t.Fatal("fixture: Known must not be empty")
	}

	t.Run("identity", func(t *testing.T) {
		if p.Name() == "" {
			t.Error("Name() is empty")
		}
		if len(caps.Markets) == 0 {
			t.Error("Capabilities.Markets is empty")
		}
		if len(caps.Intervals) == 0 {
			t.Error("Capabilities.Intervals is empty")
		}
	})

	t.Run("quote known", func(t *testing.T) {
		for _, sym := range fx.Known {
			q, err := p.Quote(ctx, sym)
			if err != nil {
				t.Errorf("Quote(%s): %v", sym, err)
				continue
			}
			if q.Symbol != sym {
				t.Errorf("Quote(%s).Symbol = %s", sym, q.Symbol)
			}
			if q.Price <= 0 {
				t.Errorf("Quote(%s).Price = %v, want > 0", sym, q.Price)
			}
			if want := currencyFor(sym); q.Currency != want {
				t.Errorf("Quote(%s).Currency = %q, want %q", sym, q.Currency, want)
			}
			if q.Source != p.Name() {
				t.Errorf("Quote(%s).Source = %q, want %q", sym, q.Source, p.Name())
			}
			if q.Stale {
				t.Errorf("Quote(%s).Stale = true; only the cache decorator sets it", sym)
			}
			if q.DayHigh > 0 && q.DayLow > q.DayHigh {
				t.Errorf("Quote(%s): DayLow %v > DayHigh %v", sym, q.DayLow, q.DayHigh)
			}
		}
	})

	t.Run("quote unknown is ErrNotFound", func(t *testing.T) {
		_, err := p.Quote(ctx, fx.Unknown)
		if !errors.Is(err, provider.ErrNotFound) {
			t.Errorf("Quote(%s) err = %v, want ErrNotFound", fx.Unknown, err)
		}
	})

	if fx.Unsupported != nil {
		t.Run("quote unsupported market is ErrUnsupported", func(t *testing.T) {
			if caps.SupportsMarket(fx.Unsupported.Market) {
				t.Fatalf("fixture: %s is in a supported market", fx.Unsupported)
			}
			_, err := p.Quote(ctx, *fx.Unsupported)
			if !errors.Is(err, provider.ErrUnsupported) {
				t.Errorf("Quote(%s) err = %v, want ErrUnsupported", fx.Unsupported, err)
			}
		})
	}

	t.Run("canceled context", func(t *testing.T) {
		cctx, cancel := context.WithCancel(ctx)
		cancel()
		if _, err := p.Quote(cctx, fx.Known[0]); err == nil {
			t.Error("Quote with canceled context returned nil error")
		}
	})

	t.Run("history", func(t *testing.T) {
		sym := fx.Known[0]
		for _, tc := range rangeCases(caps) {
			s, err := p.History(ctx, sym, tc.rng, tc.iv)
			if err != nil {
				t.Errorf("History(%s, %s, %s): %v", sym, tc.rng, tc.iv, err)
				continue
			}
			checkSeries(t, p, sym, tc.rng, tc.iv, s)
		}
	})

	t.Run("history invalid range is ErrInvalidArgument", func(t *testing.T) {
		_, err := p.History(ctx, fx.Known[0], provider.Range("2y"), "")
		if !errors.Is(err, provider.ErrInvalidArgument) {
			t.Errorf("err = %v, want ErrInvalidArgument", err)
		}
		_, err = p.History(ctx, fx.Known[0], provider.Range5Y, provider.Interval5m)
		if !errors.Is(err, provider.ErrInvalidArgument) {
			t.Errorf("5y/5m err = %v, want ErrInvalidArgument", err)
		}
	})

	t.Run("history unknown is ErrNotFound", func(t *testing.T) {
		_, err := p.History(ctx, fx.Unknown, provider.Range1M, "")
		if !errors.Is(err, provider.ErrNotFound) {
			t.Errorf("err = %v, want ErrNotFound", err)
		}
	})

	t.Run("search", func(t *testing.T) {
		if !caps.Search {
			if _, err := p.Search(ctx, "x"); !errors.Is(err, provider.ErrUnsupported) {
				t.Errorf("Search without capability: err = %v, want ErrUnsupported", err)
			}
			return
		}
		if fx.SearchQuery != "" {
			expectResult(t, p, fx.SearchQuery, fx.SearchExpect)
		}
		if fx.BareKRCode != "" {
			expectResult(t, p, fx.BareKRCode, fx.BareKRExpect)
		}
		if _, err := p.Search(ctx, "  "); !errors.Is(err, provider.ErrInvalidArgument) {
			t.Errorf("Search(blank) err = %v, want ErrInvalidArgument", err)
		}
	})
}

type rangeCase struct {
	rng provider.Range
	iv  provider.Interval
}

// rangeCases returns each range with its default interval (""), plus each
// explicit interval the source supports.
func rangeCases(caps provider.Capabilities) []rangeCase {
	var out []rangeCase
	for _, rng := range []provider.Range{provider.Range1D, provider.Range5D, provider.Range1M, provider.Range6M, provider.Range1Y, provider.Range5Y} {
		def, _ := provider.ValidateRange(rng, "")
		if caps.SupportsInterval(def) {
			out = append(out, rangeCase{rng, ""})
		}
		for _, iv := range caps.Intervals {
			if iv == def {
				continue
			}
			if _, err := provider.ValidateRange(rng, iv); err == nil {
				out = append(out, rangeCase{rng, iv})
			}
		}
	}
	return out
}

func checkSeries(t *testing.T, p provider.Provider, sym provider.Symbol, rng provider.Range, iv provider.Interval, s provider.Series) {
	t.Helper()
	wantIv, _ := provider.ValidateRange(rng, iv)
	label := sym.String() + " " + string(rng) + "/" + string(wantIv)
	if s.Symbol != sym || s.Range != rng || s.Interval != wantIv {
		t.Errorf("%s: series header = %s %s/%s", label, s.Symbol, s.Range, s.Interval)
	}
	if s.Source != p.Name() {
		t.Errorf("%s: Source = %q", label, s.Source)
	}
	if s.Currency != currencyFor(sym) {
		t.Errorf("%s: Currency = %q", label, s.Currency)
	}
	if len(s.Candles) == 0 {
		t.Errorf("%s: no candles", label)
		return
	}
	for i, c := range s.Candles {
		if i > 0 && c.Time <= s.Candles[i-1].Time {
			t.Errorf("%s: candle %d time %d not after %d", label, i, c.Time, s.Candles[i-1].Time)
			return
		}
		if c.Low <= 0 || c.Low > min(c.Open, c.Close) || c.High < max(c.Open, c.Close) || c.Volume < 0 {
			t.Errorf("%s: candle %d inconsistent: %+v", label, i, c)
			return
		}
	}
}

func expectResult(t *testing.T, p provider.Provider, q string, want provider.Symbol) {
	t.Helper()
	rs, err := p.Search(context.Background(), q)
	if err != nil {
		t.Errorf("Search(%q): %v", q, err)
		return
	}
	for _, r := range rs {
		if r.Symbol == want {
			if r.Name == "" {
				t.Errorf("Search(%q): %s has empty Name", q, want)
			}
			return
		}
	}
	t.Errorf("Search(%q) = %v, want it to include %s", q, rs, want)
}

func currencyFor(sym provider.Symbol) string {
	if sym.Market.Region() == provider.RegionKR {
		return "KRW"
	}
	return "USD"
}
