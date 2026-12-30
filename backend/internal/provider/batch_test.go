package provider

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"github.com/Innfi/fantastic-barnacle/backend/internal/stock"
)

// fakeProvider quotes everything except symbols with code "BAD".
type fakeProvider struct{ Provider }

func (fakeProvider) Quote(_ context.Context, sym stock.Symbol) (stock.Quote, error) {
	if sym.Code == "BAD" {
		return stock.Quote{}, fmt.Errorf("%w: %s", ErrNotFound, sym)
	}
	return stock.Quote{Symbol: sym, Price: 1}, nil
}

func TestFetchQuotes(t *testing.T) {
	var syms []stock.Symbol
	for _, c := range []string{"A", "B", "BAD", "C", "D"} {
		syms = append(syms, stock.MustParseSymbol(c))
	}
	res := FetchQuotes(context.Background(), fakeProvider{}, syms)

	if len(res) != len(syms) {
		t.Fatalf("got %d results", len(res))
	}
	for i, r := range res {
		if r.Symbol != syms[i] {
			t.Errorf("result %d symbol = %s, want %s (order must be preserved)", i, r.Symbol, syms[i])
		}
		if syms[i].Code == "BAD" {
			if !errors.Is(r.Err, ErrNotFound) {
				t.Errorf("BAD err = %v", r.Err)
			}
		} else if r.Err != nil || r.Value.Symbol != syms[i] {
			t.Errorf("%s: %+v", syms[i], r)
		}
	}
}
