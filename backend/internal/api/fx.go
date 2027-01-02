package api

import (
	"net/http"

	"github.com/Innfi/fantastic-barnacle/backend/internal/stock"
)

// FXResponse is the body of GET /api/fx: one Base costs Rate Quote.
type FXResponse struct {
	Base  string  `json:"base"`
	Quote string  `json:"quote"`
	Rate  float64 `json:"rate"`
	Time  int64   `json:"time"`  // unix seconds of the rate
	Stale bool    `json:"stale"` // served from cache because the source failed
}

func (h *Handlers) fx(r *http.Request) (any, error) {
	q, err := h.p.Quote(r.Context(), stock.USDKRW)
	if err != nil {
		return nil, err
	}
	return FXResponse{Base: "USD", Quote: "KRW", Rate: q.Price, Time: q.MarketTime, Stale: q.Stale}, nil
}
