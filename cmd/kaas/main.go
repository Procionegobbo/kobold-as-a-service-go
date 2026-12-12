// Command kaas runs Kobold As A Service.
//
// This file is the composition root: the only place that knows every
// concrete adapter. It builds them, plugs them into the ports and starts
// the HTTP server. Everything else only sees interfaces.
package main

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/Procionegobbo/kobold-as-a-service-go/internal/adapters/httpapi"
	"github.com/Procionegobbo/kobold-as-a-service-go/internal/adapters/polygen"
	"github.com/Procionegobbo/kobold-as-a-service-go/internal/adapters/ratelimit"
	"github.com/Procionegobbo/kobold-as-a-service-go/internal/config"
	"github.com/Procionegobbo/kobold-as-a-service-go/internal/core/service"
)

func main() {
	log := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	if err := run(log); err != nil {
		log.Error("fatal", "err", err)
		os.Exit(1)
	}
}

// run returns errors instead of calling os.Exit, so that deferred calls
// run and the logic stays testable.
func run(log *slog.Logger) error {
	cfg, err := config.FromEnv()
	if err != nil {
		return err
	}

	// Outgoing adapters.
	var grammars fs.FS = polygen.Embedded()
	if cfg.GrammarDir != "" {
		grammars = os.DirFS(cfg.GrammarDir)
	}
	gen, err := polygen.New(grammars)
	if err != nil {
		return fmt.Errorf("loading grammars: %w", err)
	}
	limiter := ratelimit.NewMemory(cfg.RateLimit, cfg.RateBurst, 10*time.Minute)

	// Core.
	svc := service.NewKoboldService(gen)

	// Incoming adapter.
	router := httpapi.NewRouter(httpapi.Options{
		Service:       svc,
		Limiter:       limiter,
		BypassKeys:    cfg.Bypassers,
		TrustProxy:    cfg.TrustProxy,
		RatePerSecond: cfg.RateLimit,
		PublicURL:     cfg.PublicURL,
		Logger:        log,
	})

	srv := &http.Server{
		Addr:              cfg.Addr,
		Handler:           router,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       10 * time.Second,
		WriteTimeout:      10 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	// ctx is cancelled on Ctrl-C or SIGTERM (what Docker sends on stop).
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	go limiter.RunCleanup(time.Minute, ctx.Done())

	errc := make(chan error, 1)
	go func() {
		log.Info("listening", "addr", cfg.Addr, "languages", gen.Languages(),
			"rate_limit", cfg.RateLimit, "bypass_keys", len(cfg.Bypassers))
		errc <- srv.ListenAndServe()
	}()

	select {
	case err := <-errc:
		return err
	case <-ctx.Done():
	}

	log.Info("shutting down")
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		return err
	}
	if err := <-errc; !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}
