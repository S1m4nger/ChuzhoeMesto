package main

import (
	"context"
	"log"
	"time"

	"chuzhoe-mesto/backend/internal/app"
	"chuzhoe-mesto/backend/internal/evidence/postgres"
	"github.com/jackc/pgx/v5/pgxpool"
)

func main() {
	cfg, err := app.LoadConfig()
	if err != nil {
		log.Fatal(err)
	}
	store, err := app.NewObjectStore(cfg)
	if err != nil || store == nil {
		log.Fatal("storage must be configured")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	db, err := pgxpool.New(ctx, cfg.DatabaseURL)
	if err != nil {
		log.Fatal("database configuration invalid")
	}
	defer db.Close()
	if err = postgres.CleanupEvidence(ctx, db, store); err != nil {
		log.Fatal("cleanup incomplete; retry required")
	}
	log.Print("evidence cleanup completed")
}
