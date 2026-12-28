package api

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"time"

	"github.com/Innfi/fantastic-barnacle/backend/internal/market"
	"github.com/Innfi/fantastic-barnacle/backend/internal/provider"
)

// StreamConfig controls /api/stream timing.
type StreamConfig struct {
	QuoteInterval time.Duration // quote push while a subscribed market is open or settling
	Settle        time.Duration // how long pushes continue after a close, for delayed sources
	MarketCheck   time.Duration // how often open/closed state is re-evaluated
	Heartbeat     time.Duration // comment line to detect dead connections
	Retry         time.Duration // browser EventSource reconnect delay
}

// DefaultStreamConfig matches PLAN.md.
func DefaultStreamConfig() StreamConfig {
	return StreamConfig{
		QuoteInterval: 60 * time.Second,
		Settle:        25 * time.Minute, // Yahoo's KRX quotes lag about 20 minutes
		MarketCheck:   time.Minute,
		Heartbeat:     30 * time.Second,
		Retry:         5 * time.Second,
	}
}

type marketSnapshot = map[provider.Region]market.Status

// stream serves GET /api/stream?symbols=... as Server-Sent Events.
//
// Events: "market" (open/closed per region), "quotes" (QuotesResponse),
// "error" ({"message"}) when a whole batch fails; ": ping" comments as
// heartbeat. One connection per tab; the cached provider dedupes upstream
// calls across connections.
func (h *Handlers) stream(w http.ResponseWriter, r *http.Request) {
	syms, err := parseSymbolList(r.URL.Query().Get("symbols"))
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	rc := http.NewResponseController(w)
	// The server's WriteTimeout would kill a long-lived stream; lift it for
	// this response only. ErrNotSupported (e.g. test recorders) is harmless.
	_ = rc.SetWriteDeadline(time.Time{})

	hdr := w.Header()
	hdr.Set("Content-Type", "text/event-stream")
	hdr.Set("Cache-Control", "no-cache")
	hdr.Set("Connection", "keep-alive")
	hdr.Set("X-Accel-Buffering", "no") // disable buffering if ever behind a proxy
	w.WriteHeader(http.StatusOK)

	ctx, cancel := context.WithCancel(r.Context())
	defer cancel()
	defer context.AfterFunc(h.streams, cancel)() // server shutting down
	sw := &sseWriter{w: w, rc: rc}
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
			if openChanged(status, next) {
				if !sw.event("market", next) {
					return
				}
				// A subscribed market just closed: push right away. Later ticks
				// pick up a delayed closing price (see quotesMoving).
				if justClosed(status, next, regions) && !h.pushQuotes(ctx, sw, syms) {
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
func (h *Handlers) pushQuotes(ctx context.Context, sw *sseWriter, syms []provider.Symbol) bool {
	resp, firstErr := h.fetchQuotes(ctx, syms)
	if ctx.Err() != nil {
		return false
	}
	if len(resp.Quotes) == 0 && firstErr != nil {
		if statusFor(firstErr) >= 500 {
			slog.Warn("stream: quote batch failed", "err", firstErr)
		}
		return sw.event("error", map[string]string{"message": publicMessage(firstErr)})
	}
	return sw.event("quotes", resp)
}

// quotesMoving reports whether prices in regions can still change: a market is
// open, or closed so recently that a delayed source has yet to show the close.
func (h *Handlers) quotesMoving(regions map[provider.Region]bool) bool {
	now := h.now()
	return anyOpen(h.marketAt(now), regions) || anyOpen(h.marketAt(now.Add(-h.Stream.Settle)), regions)
}

func regionsOf(syms []provider.Symbol) map[provider.Region]bool {
	out := map[provider.Region]bool{}
	for _, s := range syms {
		out[s.Region()] = true
	}
	return out
}

func anyOpen(st marketSnapshot, regions map[provider.Region]bool) bool {
	for r := range regions {
		if st[r].Open {
			return true
		}
	}
	return false
}

func openChanged(a, b marketSnapshot) bool {
	for _, r := range market.Regions {
		if a[r].Open != b[r].Open {
			return true
		}
	}
	return false
}

func justClosed(before, after marketSnapshot, regions map[provider.Region]bool) bool {
	for r := range regions {
		if before[r].Open && !after[r].Open {
			return true
		}
	}
	return false
}

// sseWriter writes SSE frames and flushes each. Methods return false once a
// write fails (client gone).
type sseWriter struct {
	w  http.ResponseWriter
	rc *http.ResponseController
}

func (s *sseWriter) event(name string, v any) bool {
	data, err := json.Marshal(v)
	if err != nil {
		slog.Error("stream: marshal event", "event", name, "err", err)
		return false
	}
	return s.write(fmt.Sprintf("event: %s\ndata: %s\n\n", name, data))
}

func (s *sseWriter) comment(text string) bool { return s.write(": " + text + "\n\n") }

func (s *sseWriter) retry(d time.Duration) bool {
	return s.write(fmt.Sprintf("retry: %d\n\n", d.Milliseconds()))
}

func (s *sseWriter) write(frame string) bool {
	if _, err := s.w.Write([]byte(frame)); err != nil {
		return false
	}
	return s.rc.Flush() == nil
}
