// siteapi serves the exchange website's REST API from the QUIK database,
// read-only. It runs apart from the trading gateway.
package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/fix-gateway/backend/internal/platform/db"
	"github.com/fix-gateway/backend/internal/quikexport"
	"github.com/fix-gateway/backend/internal/siteapi"
)

// minKeyLength keeps the website key out of guessing range.
const minKeyLength = 32

func main() {
	log := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	if err := run(log); err != nil {
		log.Error("siteapi stopped", "error", err)
		os.Exit(1)
	}
}

func run(log *slog.Logger) error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	key := os.Getenv("SITEAPI_KEY")
	if len(key) < minKeyLength {
		return errors.New("SITEAPI_KEY must be at least 32 characters")
	}
	quikURL := os.Getenv("QUIK_EXPORT_DATABASE_URL")
	if quikURL == "" {
		return errors.New("QUIK_EXPORT_DATABASE_URL is required")
	}
	quikPool, err := db.OpenReadOnly(ctx, quikURL)
	if quikPool == nil {
		return err
	}
	defer quikPool.Close()
	if err != nil {
		log.Warn("QUIK database unavailable at startup; will retry on each read", "error", err)
	}
	store := quikexport.NewStore(quikPool)

	// The classes chosen in the gateway console ("Классы QUIK") limit the site
	// as every other consumer. Without the gateway database every class is served.
	if gatewayURL := os.Getenv("DATABASE_URL"); gatewayURL != "" {
		gatewayPool, err := db.OpenReadOnly(ctx, gatewayURL)
		if gatewayPool == nil {
			return err
		}
		defer gatewayPool.Close()
		if err != nil {
			log.Warn("gateway database unavailable at startup; will retry on each read", "error", err)
		}
		store.SetServedClasses(quikexport.NewClassSettings(gatewayPool).Classes)
	} else {
		log.Warn("DATABASE_URL not set: every QUIK class is served")
	}

	addr := os.Getenv("SITEAPI_ADDR")
	if addr == "" {
		addr = ":8090"
	}
	srv := &http.Server{
		Addr:              addr,
		Handler:           siteapi.New(store, key, log).Handler(),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       10 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       60 * time.Second,
	}
	errs := make(chan error, 1)
	go func() { errs <- srv.ListenAndServe() }()
	log.Info("siteapi listening", "addr", addr)
	select {
	case err := <-errs:
		return err
	case <-ctx.Done():
	}
	shutdown, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	return srv.Shutdown(shutdown)
}
