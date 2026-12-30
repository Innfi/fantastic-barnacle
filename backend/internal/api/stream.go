package api

import (
	"context"
	"net/http"
	"slices"
	"time"

	"github.com/Innfi/fantastic-barnacle/backend/internal/stock"
)

// StreamConfig controls /api/stream timing.
type StreamConfig struct {
	QuoteInterval time.Duration // quote push while a subscribed market is open or settling
	CloseMargin   time.Duration // extra time after a close, on top of the source's quote delay
	MarketCheck   time.Duration // how often open/closed state is re-evaluated
	Heartbeat     time.Duration // comment line to detect dead connections
	Retry         time.Duration // browser EventSource reconnect delay
}

// DefaultStreamConfig matches PLAN.md.
func DefaultStreamConfig() StreamConfig {
	return StreamConfig{
		QuoteInterval: 60 * time.Second,
		CloseMargin:   5 * time.Minute,
		MarketCheck:   time.Minute,
		Heartbeat:     30 * time.Second,
		Retry:         5 * time.Second,
	}
}

// stream serves GET /api/stream?symbols=... as Server-Sent Events.
//
// Events: "market" (open/closed per region), "quotes" (QuotesResponse),
// "error" ({"message"}) when a whole batch fails; ": ping" comments as
// heartbeat. One connection per tab; the cached provider dedupes upstream
// calls across connections.
func (h *Handlers) stream(w http.ResponseWriter, r *http.Request) {
	syms, err := parseSymbolList(r.URL.Query().Get("symbols"))
	if err != nil {
		respondError(w, err)
		return
	}

	ctx, cancel := context.WithCancel(r.Context())
	defer cancel()
	defer context.AfterFunc(h.streams, cancel)() // server shutting down
	sw := startSSE(w)
	cfg := h.Stream
	regions := regionsOf(syms)
	status := h.marketAt(h.now())

	if !sw.retry(cfg.Retry) || !sw.event("market", status) || !h.pushQuotes(ctx, sw, syms) {
		return
	}

	quoteTick := time.NewTicker(cfg.QuoteInterval)
	marketTick := time.NewTicker(cfg.MarketCheck)
	heartbeat := time.NewTicker(cfg.Heartbeat)
	defer quoteTick.Stop()
	defer marketTick.Stop()
	defer heartbeat.Stop()

	for {
		select {
		case <-ctx.Done():
			return

		case <-quoteTick.C:
			if h.quotesMoving(regions) && !h.pushQuotes(ctx, sw, syms) {
				return
			}

		case <-marketTick.C:
			next := h.marketAt(h.now())
			if next.SessionChanged(status) {
				if !sw.event("market", next) {
					return
				}
				// A subscribed market just closed: push right away. Later ticks
				// pick up a delayed closing price (see quotesMoving).
				closed := slices.ContainsFunc(regions, func(r stock.Region) bool { return next.JustClosed(status, r) })
				if closed && !h.pushQuotes(ctx, sw, syms) {
					return
				}
			}
			status = next

		case <-heartbeat.C:
			if !sw.comment("ping") {
				return
			}
		}
	}
}

// pushQuotes fetches and sends one "quotes" event, or an "error" event when
// every symbol failed. Returns false if the stream should end.
func (h *Handlers) pushQuotes(ctx context.Context, sw *sseWriter, syms []stock.Symbol) bool {
	resp, firstErr := h.fetchQuotes(ctx, syms)
	if ctx.Err() != nil {
		return false
	}
	if len(resp.Quotes) == 0 && firstErr != nil {
		return sw.event("error", map[string]string{"message": publicMessage(firstErr)})
	}
	return sw.event("quotes", resp)
}

// quotesMoving reports whether the source's quotes for any of regions can still
// change, given how far they trail the market.
func (h *Handlers) quotesMoving(regions []stock.Region) bool {
	now, delay := h.now(), h.p.Capabilities().QuoteDelay
	return slices.ContainsFunc(regions, func(r stock.Region) bool {
		return h.marketAt.PricesMoving(r, now, delay[r]+h.Stream.CloseMargin)
	})
}

// regionsOf lists the distinct regions of syms.
func regionsOf(syms []stock.Symbol) []stock.Region {
	var out []stock.Region
	for _, s := range syms {
		if r := s.Region(); !slices.Contains(out, r) {
			out = append(out, r)
		}
	}
	return out
}
