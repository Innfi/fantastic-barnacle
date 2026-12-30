// Command server runs the stock dashboard backend and serves the embedded frontend.
package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/Innfi/fantastic-barnacle/backend/internal/api"
	"github.com/Innfi/fantastic-barnacle/backend/internal/config"
	"github.com/Innfi/fantastic-barnacle/backend/internal/provider"
	"github.com/Innfi/fantastic-barnacle/backend/internal/provider/cached"
	"github.com/Innfi/fantastic-barnacle/backend/internal/provider/intercept"
	"github.com/Innfi/fantastic-barnacle/backend/internal/provider/registry"
	"github.com/Innfi/fantastic-barnacle/backend/web"
)

// maxUpstreamCalls caps calls to the data source in flight, over all clients.
const maxUpstreamCalls = 5

func main() {
	if err := run(); err != nil {
		slog.Error("server exited", "err", err)
		os.Exit(1)
	}
}

func run() error {
	cfg, err := config.Load(os.Getenv)
	if err != nil {
		return err
	}

	if cfg.FallbackProvider != "" {
		return errors.New("FALLBACK_PROVIDER is not implemented yet; unset it")
	}
	hc := &http.Client{} // timeouts are applied per call by each source
	source, err := registry.New(provider.Config{Name: cfg.Provider, Timeout: cfg.HTTPTimeout}, hc)
	if err != nil {
		return err
	}
	// Below the cache, so only real upstream calls are limited and logged.
	source = intercept.New(source, intercept.Limit(maxUpstreamCalls), intercept.LogFailures(nil))
	p := cached.New(source, cached.DefaultTTLs().ForStreamInterval(cfg.StreamInterval), nil)
	handlers := api.NewHandlers(p, nil)
	handlers.Stream.QuoteInterval = cfg.StreamInterval

	srv := &http.Server{
		Addr:              cfg.ListenAddr(),
		Handler:           api.LogRequests(api.NewRouter(handlers, web.Handler())),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       10 * time.Second,
		WriteTimeout:      30 * time.Second, // SSE handler clears this per response
		IdleTimeout:       120 * time.Second,
	}

	srv.RegisterOnShutdown(handlers.CloseStreams)

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	errCh := make(chan error, 1)
	go func() {
		slog.Info("listening", "url", "http://"+cfg.ListenAddr(), "provider", cfg.Provider)
		errCh <- srv.ListenAndServe()
	}()

	select {
	case err := <-errCh:
		return fmt.Errorf("listen: %w", err)
	case <-ctx.Done():
	}

	slog.Info("shutting down")
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		return fmt.Errorf("shutdown: %w", err)
	}
	if err := <-errCh; !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}
