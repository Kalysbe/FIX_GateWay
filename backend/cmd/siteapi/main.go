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
	"github.com/fix-gateway/backend/internal/sitekeys"
)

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

	// Each website has its own key, issued in the console ("Ключи сайтов") and
	// read from the gateway database. The earlier single SITEAPI_KEY still works
	// as the site "site" while it is set.
	keys, err := siteapi.NewKeySet(os.Getenv("SITEAPI_KEY"))
	if err != nil {
		return err
	}
	gatewayURL := os.Getenv("DATABASE_URL")
	if gatewayURL == "" {
		return errors.New("DATABASE_URL is required: website keys and the served classes are in the gateway database")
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

	// The gateway database, read-only: the website keys and the classes chosen
	// in the console ("Классы QUIK"), which limit the site as every other consumer.
	gatewayPool, err := db.OpenReadOnly(ctx, gatewayURL)
	if gatewayPool == nil {
		return err
	}
	defer gatewayPool.Close()
	if err != nil {
		log.Warn("gateway database unavailable at startup; will retry", "error", err)
	}
	store.SetServedClasses(quikexport.NewClassSettings(gatewayPool).Classes)
	go keys.Run(ctx, sitekeys.NewStore(gatewayPool).Active, siteapi.KeyRefresh, log)

	addr := os.Getenv("SITEAPI_ADDR")
	if addr == "" {
		addr = ":8090"
	}
	api := siteapi.New(store, keys, log)
	go api.RunStats(ctx, siteapi.StatsInterval)
	srv := &http.Server{
		Addr:              addr,
		Handler:           api.Handler(),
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
