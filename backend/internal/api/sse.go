package api

import (
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"time"
)

// startSSE sends the event stream headers and returns a writer for the body.
func startSSE(w http.ResponseWriter) *sseWriter {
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
	return &sseWriter{w: w, rc: rc}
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
