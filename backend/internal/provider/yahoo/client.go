package yahoo

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"

	"github.com/Innfi/fantastic-barnacle/backend/internal/provider"
	"github.com/Innfi/fantastic-barnacle/backend/internal/stock"
)

const (
	// Yahoo rejects requests without a browser-like User-Agent.
	userAgent    = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0 Safari/537.36"
	maxBodyBytes = 8 << 20
)

// chart fetches and validates one chart result.
func (s *Source) chart(ctx context.Context, sym stock.Symbol, rng stock.Range, iv stock.Interval) (chartResult, error) {
	params := url.Values{"range": {string(rng)}, "interval": {string(iv)}, "includePrePost": {"false"}}
	var resp chartResponse
	if err := s.get(ctx, "/v8/finance/chart/"+url.PathEscape(sym.String())+"?"+params.Encode(), &resp); err != nil {
		return chartResult{}, fmt.Errorf("%s: %w", sym, err)
	}
	if e := resp.Chart.Error; e != nil {
		if strings.EqualFold(e.Code, "Not Found") {
			return chartResult{}, fmt.Errorf("%w: %s", provider.ErrNotFound, sym)
		}
		return chartResult{}, fmt.Errorf("%w: %s: %s: %s", provider.ErrUpstream, sym, e.Code, e.Description)
	}
	if len(resp.Chart.Result) == 0 {
		return chartResult{}, fmt.Errorf("%w: %s", provider.ErrNotFound, sym)
	}
	r := resp.Chart.Result[0]
	if !strings.EqualFold(r.Meta.Symbol, sym.String()) || !typeMatches(sym, r.Meta.InstrumentType) {
		return chartResult{}, fmt.Errorf("%w: %s (yahoo returned %s %s)", provider.ErrNotFound, sym, r.Meta.Symbol, r.Meta.InstrumentType)
	}
	if r.Meta.RegularMarketPrice <= 0 {
		return chartResult{}, fmt.Errorf("%w: %s: no price", provider.ErrUpstream, sym)
	}
	return r, nil
}

// errBadRequest marks Yahoo's HTTP 400, on top of ErrUpstream. It is not
// ErrInvalidArgument: arguments were validated before the call, and that
// error's text is shown to clients.
var errBadRequest = errors.New("yahoo HTTP 400")

// get performs a GET with timeout and maps HTTP failures to sentinel errors.
func (s *Source) get(ctx context.Context, pathAndQuery string, v any) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	cctx, cancel := context.WithTimeout(ctx, s.timeout)
	defer cancel()

	req, err := http.NewRequestWithContext(cctx, http.MethodGet, s.base+pathAndQuery, nil)
	if err != nil {
		return fmt.Errorf("%w: build request: %v", provider.ErrUpstream, err)
	}
	req.Header.Set("User-Agent", userAgent)
	req.Header.Set("Accept", "application/json")

	resp, err := s.hc.Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return ctx.Err() // caller canceled: not an upstream fault
		}
		return fmt.Errorf("%w: %v", provider.ErrUpstream, err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxBodyBytes))
	if err != nil {
		return fmt.Errorf("%w: read body: %v", provider.ErrUpstream, err)
	}

	switch {
	case resp.StatusCode == http.StatusOK:
	case resp.StatusCode == http.StatusNotFound:
		// Body still carries {"chart":{"error":{"code":"Not Found"}}}; decode below if possible.
		if json.Unmarshal(body, v) == nil {
			return nil
		}
		return provider.ErrNotFound
	case resp.StatusCode == http.StatusTooManyRequests:
		return fmt.Errorf("%w: yahoo HTTP 429", provider.ErrRateLimited)
	case resp.StatusCode == http.StatusBadRequest:
		return fmt.Errorf("%w: %w: %s", provider.ErrUpstream, errBadRequest, snippet(body))
	default:
		return fmt.Errorf("%w: yahoo HTTP %d: %s", provider.ErrUpstream, resp.StatusCode, snippet(body))
	}
	if err := json.Unmarshal(body, v); err != nil {
		return fmt.Errorf("%w: decode: %v", provider.ErrUpstream, err)
	}
	return nil
}

func snippet(b []byte) string {
	s := strings.TrimSpace(string(b))
	if len(s) > 200 {
		s = s[:200] + "…"
	}
	return s
}
