package provider

import (
	"net/http"
	"time"
)

// Config is passed to a source constructor.
type Config struct {
	Name    string            // registry name: "yahoo", "mock", ...
	Timeout time.Duration     // per upstream call
	APIKey  string            // empty for keyless sources
	Extra   map[string]string // source-specific options
}

// Factory builds a source. hc is shared across sources (connection reuse);
// sources apply cfg.Timeout per call via context.
type Factory func(cfg Config, hc *http.Client) (Provider, error)
