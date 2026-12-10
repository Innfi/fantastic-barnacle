// Package registry maps source names to constructors. It is separate from
// package provider because sources import provider (import cycle otherwise).
package registry

import (
	"fmt"
	"maps"
	"net/http"
	"slices"

	"github.com/Innfi/fantastic-barnacle/backend/internal/provider"
	"github.com/Innfi/fantastic-barnacle/backend/internal/provider/mock"
	"github.com/Innfi/fantastic-barnacle/backend/internal/provider/yahoo"
)

// sources lists every available data source. Adding one = one line here.
var sources = map[string]provider.Factory{
	"mock":  mock.New,
	"yahoo": yahoo.New,
}

// Names returns the registered source names, sorted.
func Names() []string { return slices.Sorted(maps.Keys(sources)) }

// New builds the source named cfg.Name. Unknown names fail at startup.
func New(cfg provider.Config, hc *http.Client) (provider.Provider, error) {
	f, ok := sources[cfg.Name]
	if !ok {
		return nil, fmt.Errorf("unknown provider %q (available: %v)", cfg.Name, Names())
	}
	p, err := f(cfg, hc)
	if err != nil {
		return nil, fmt.Errorf("provider %q: %w", cfg.Name, err)
	}
	return p, nil
}
