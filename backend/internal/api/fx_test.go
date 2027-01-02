package api

import (
	"fmt"
	"net/http"
	"testing"

	"github.com/Innfi/fantastic-barnacle/backend/internal/provider"
	"github.com/Innfi/fantastic-barnacle/backend/internal/provider/mock"
)

func TestFX(t *testing.T) {
	rec := serve(mockRouter(), http.MethodGet, "/api/fx")
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d: %s", rec.Code, rec.Body)
	}
	fx := decode[FXResponse](t, rec.Body.Bytes())
	if fx.Base != "USD" || fx.Quote != "KRW" || fx.Rate < 1300 || fx.Rate > 1500 || fx.Time != testNow.Unix() {
		t.Errorf("fx = %+v", fx)
	}

	down := router(failing{mock.NewWithClock(nil), fmt.Errorf("%w: x", provider.ErrUpstream)})
	if rec := serve(down, http.MethodGet, "/api/fx"); rec.Code != http.StatusBadGateway {
		t.Errorf("upstream failure: status %d", rec.Code)
	}
}

// The pair is internal: it must not be reachable as a watchlist symbol.
func TestFXPairIsNotASymbol(t *testing.T) {
	if rec := serve(mockRouter(), http.MethodGet, "/api/quotes?symbols=KRW=X"); rec.Code != http.StatusBadRequest {
		t.Errorf("quotes: status %d", rec.Code)
	}
	rec := serve(mockRouter(), http.MethodGet, "/api/search?q=krw")
	if rs := decode[map[string][]any](t, rec.Body.Bytes())["results"]; len(rs) != 0 {
		t.Errorf("search results = %v", rs)
	}
}
