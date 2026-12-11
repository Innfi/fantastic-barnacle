package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func serve(h http.Handler, method, target string) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(method, target, nil))
	return rec
}

func TestRouter(t *testing.T) {
	static := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte("static"))
	})
	h := LogRequests(NewRouter(NewHandlers(nil, nil), static))

	t.Run("healthz", func(t *testing.T) {
		rec := serve(h, http.MethodGet, "/healthz")
		var body map[string]string
		if rec.Code != http.StatusOK || json.Unmarshal(rec.Body.Bytes(), &body) != nil || body["status"] != "ok" {
			t.Fatalf("got %d %q", rec.Code, rec.Body.String())
		}
		if ct := rec.Header().Get("Content-Type"); ct != "application/json" {
			t.Fatalf("Content-Type = %q", ct)
		}
	})

	t.Run("healthz wrong method", func(t *testing.T) {
		if rec := serve(h, http.MethodPost, "/healthz"); rec.Code != http.StatusMethodNotAllowed {
			t.Fatalf("got %d", rec.Code)
		}
	})

	t.Run("unknown api path is JSON 404, not the SPA", func(t *testing.T) {
		rec := serve(h, http.MethodGet, "/api/nope")
		var body map[string]string
		if rec.Code != http.StatusNotFound || json.Unmarshal(rec.Body.Bytes(), &body) != nil || body["error"] == "" {
			t.Fatalf("got %d %q", rec.Code, rec.Body.String())
		}
	})

	t.Run("static rejects writes", func(t *testing.T) {
		if rec := serve(h, http.MethodPost, "/watchlist"); rec.Code != http.StatusMethodNotAllowed {
			t.Fatalf("got %d", rec.Code)
		}
	})

	t.Run("other paths go to static", func(t *testing.T) {
		rec := serve(h, http.MethodGet, "/watchlist")
		if rec.Code != http.StatusOK || rec.Body.String() != "static" {
			t.Fatalf("got %d %q", rec.Code, rec.Body.String())
		}
	})
}
