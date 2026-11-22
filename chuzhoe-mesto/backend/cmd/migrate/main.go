package main

import (
	"chuzhoe-mesto/backend/migrations"
	"context"
	"github.com/jackc/pgx/v5/pgxpool"
	"log"
	"os"
	"time"
)

func main() {
	if len(os.Args) != 2 {
		log.Fatal("usage: migrate up|down (down deletes application data)")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	db, err := pgxpool.New(ctx, os.Getenv("DATABASE_URL"))
	if err != nil {
		log.Fatal("invalid database configuration")
	}
	defer db.Close()
	if err = migrations.Run(ctx, db, os.Args[1]); err != nil {
		log.Fatal("migration failed: ", err)
	}
	log.Print("migration completed")
}
