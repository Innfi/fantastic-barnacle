package api

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"

	"github.com/Innfi/fantastic-barnacle/backend/internal/provider"
	"github.com/Innfi/fantastic-barnacle/backend/internal/stock"
)

// jsonFunc handles one request by returning the response body or an error.
type jsonFunc func(r *http.Request) (any, error)

// json adapts f to HTTP: it bounds the request by h.timeout and is the one
// place where results and errors become responses.
func (h *Handlers) json(f jsonFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), h.timeout)
		defer cancel()
		body, err := f(r.WithContext(ctx))
		switch {
		case r.Context().Err() != nil: // client disconnected; nobody to answer
		case err != nil:
			respondError(w, err)
		default:
			writeJSON(w, http.StatusOK, body)
		}
	}
}

// badRequest is a request error whose text is shown to the client.
type badRequest string

func (e badRequest) Error() string { return string(e) }

func respondError(w http.ResponseWriter, err error) {
	status := statusFor(err)
	if status == http.StatusInternalServerError {
		slog.Error("unexpected error", "err", err) // upstream failures are logged by intercept.LogFailures
	}
	writeError(w, status, publicMessage(err))
}

// statusFor maps errors to HTTP status codes.
func statusFor(err error) int {
	var bad badRequest
	switch {
	case errors.As(err, &bad), errors.Is(err, stock.ErrInvalidSymbol), errors.Is(err, stock.ErrInvalidArgument):
		return http.StatusBadRequest
	case errors.Is(err, provider.ErrNotFound):
		return http.StatusNotFound
	case errors.Is(err, provider.ErrUnsupported):
		return http.StatusNotImplemented
	case errors.Is(err, provider.ErrRateLimited):
		return http.StatusServiceUnavailable
	case errors.Is(err, provider.ErrUpstream):
		return http.StatusBadGateway
	case errors.Is(err, context.DeadlineExceeded):
		return http.StatusGatewayTimeout
	default:
		return http.StatusInternalServerError
	}
}

// publicMessage is a short client-facing message; details stay in server logs.
func publicMessage(err error) string {
	switch statusFor(err) {
	case http.StatusBadRequest:
		return err.Error()
	case http.StatusNotFound:
		return "symbol not found"
	case http.StatusNotImplemented:
		return "not supported by data source"
	case http.StatusServiceUnavailable:
		return "data source rate limit; try again shortly"
	case http.StatusBadGateway, http.StatusGatewayTimeout:
		return "data source unavailable"
	default:
		return "internal error"
	}
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(v); err != nil {
		slog.Warn("write json response", "err", err)
	}
}

func writeError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"error": msg})
}
