package web

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"
)

func get(t *testing.T, h http.Handler, target string) *httptest.ResponseRecorder {
	t.Helper()
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, target, nil))
	return rec
}

func TestSPAHandler(t *testing.T) {
	h := NewSPAHandler(fstest.MapFS{
		"index.html":        {Data: []byte("<html>app</html>")},
		"assets/app-123.js": {Data: []byte("console.log(1)")},
	})

	tests := []struct {
		target   string
		wantCode int
		wantBody string
	}{
		{"/", 200, "<html>app</html>"},
		{"/index.html", 301, ""}, // stdlib canonicalizes to "/"
		{"/assets/app-123.js", 200, "console.log(1)"},
		{"/some/client/route", 200, "<html>app</html>"},
		{"/assets", 200, "<html>app</html>"},
		{"/../../etc/passwd", 400, ""}, // traversal rejected
	}
	for _, tc := range tests {
		rec := get(t, h, tc.target)
		if rec.Code != tc.wantCode || !strings.Contains(rec.Body.String(), tc.wantBody) {
			t.Errorf("GET %s = %d %q, want %d containing %q", tc.target, rec.Code, rec.Body.String(), tc.wantCode, tc.wantBody)
		}
	}
}

func TestSPAHandlerNotBuilt(t *testing.T) {
	h := NewSPAHandler(fstest.MapFS{".gitkeep": {}})
	rec := get(t, h, "/")
	if rec.Code != http.StatusServiceUnavailable || !strings.Contains(rec.Body.String(), "npm run build") {
		t.Fatalf("got %d %q", rec.Code, rec.Body.String())
	}
}

func TestEmbeddedHandlerCompiles(t *testing.T) {
	// The real embed holds at least dist/.gitkeep; Handler must not panic.
	_ = Handler()
}
