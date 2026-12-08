// Package config loads server configuration from environment variables.
package config

import (
	"errors"
	"fmt"
	"net"
	"strconv"
	"time"
)

// Config holds all runtime settings. Zero secrets are required for the default setup.
type Config struct {
	Addr             string        // listen host; 127.0.0.1 keeps the server local-only
	Port             int           // listen port
	HTTPTimeout      time.Duration // timeout for upstream (data source) calls
	StreamInterval   time.Duration // SSE quote push interval
	Provider         string        // primary data source name
	FallbackProvider string        // optional secondary data source name; empty disables
}

// ListenAddr returns host:port for http.Server.
func (c Config) ListenAddr() string {
	return net.JoinHostPort(c.Addr, strconv.Itoa(c.Port))
}

// Load reads configuration using getenv (pass os.Getenv in production).
func Load(getenv func(string) string) (Config, error) {
	get := func(key, def string) string {
		if v := getenv(key); v != "" {
			return v
		}
		return def
	}

	var errs []error

	port, err := strconv.Atoi(get("PORT", "8080"))
	if err != nil || port < 1 || port > 65535 {
		errs = append(errs, fmt.Errorf("PORT: must be 1-65535, got %q", get("PORT", "8080")))
	}

	addr := get("ADDR", "127.0.0.1")
	if net.ParseIP(addr) == nil && addr != "localhost" {
		errs = append(errs, fmt.Errorf("ADDR: must be an IP address or localhost, got %q", addr))
	}

	duration := func(key, def string, min time.Duration) time.Duration {
		raw := get(key, def)
		d, err := time.ParseDuration(raw)
		if err != nil || d < min {
			errs = append(errs, fmt.Errorf("%s: must be a duration >= %s, got %q", key, min, raw))
		}
		return d
	}

	cfg := Config{
		Addr:             addr,
		Port:             port,
		HTTPTimeout:      duration("HTTP_TIMEOUT", "10s", time.Second),
		StreamInterval:   duration("STREAM_INTERVAL", "60s", 5*time.Second),
		Provider:         get("PROVIDER", "yahoo"),
		FallbackProvider: getenv("FALLBACK_PROVIDER"),
	}

	if cfg.FallbackProvider != "" && cfg.FallbackProvider == cfg.Provider {
		errs = append(errs, errors.New("FALLBACK_PROVIDER: must differ from PROVIDER"))
	}

	if err := errors.Join(errs...); err != nil {
		return Config{}, fmt.Errorf("invalid config: %w", err)
	}
	return cfg, nil
}
