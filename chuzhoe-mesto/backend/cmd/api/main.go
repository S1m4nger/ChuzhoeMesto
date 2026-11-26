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

	"chuzhoe-mesto/backend/internal/app"
	identitypostgres "chuzhoe-mesto/backend/internal/identity/postgres"
	"github.com/jackc/pgx/v5/pgxpool"
)

func main() {
	if err := run(); err != nil {
		slog.Error("server stopped", "error", err)
		os.Exit(1)
	}
}
func run() error {
	cfg, err := app.LoadConfig()
	if err != nil {
		return err
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	dbcfg, err := pgxpool.ParseConfig(cfg.DatabaseURL)
	if err != nil {
		return errors.New("invalid database configuration")
	}
	dbcfg.MaxConns = 10
	dbcfg.ConnConfig.ConnectTimeout = 5 * time.Second
	db, err := pgxpool.NewWithConfig(ctx, dbcfg)
	if err != nil {
		return errors.New("database initialization failed")
	}
	defer db.Close()
	ping, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	if db.Ping(ping) != nil {
		return errors.New("database unavailable")
	}
	if cfg.AdminEnabled {
		bootstrap, cancelBootstrap := context.WithTimeout(ctx, 10*time.Second)
		err = identitypostgres.BootstrapAdmin(bootstrap, db, os.Getenv("ADMIN_EMAIL"), os.Getenv("ADMIN_PASSWORD"))
		cancelBootstrap()
		if err != nil {
			return err
		}
	}
	store, err := app.NewObjectStore(cfg)
	if err != nil {
		return err
	}
	var handler http.Handler
	if store != nil {
		handler = app.New(db, cfg, store)
	} else {
		handler = app.New(db, cfg)
	}
	server := &http.Server{Addr: cfg.HTTPAddr, Handler: handler, ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 30 * time.Second, WriteTimeout: 35 * time.Second, IdleTimeout: 60 * time.Second, MaxHeaderBytes: 16 * 1024}
	done := make(chan error, 1)
	go func() { done <- server.ListenAndServe() }()
	slog.Info("API listening", "addr", cfg.HTTPAddr)
	select {
	case err = <-done:
		if errors.Is(err, http.ErrServerClosed) {
			return nil
		}
		return err
	case <-ctx.Done():
	}
	shutdown, cancelShutdown := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancelShutdown()
	return server.Shutdown(shutdown)
}
