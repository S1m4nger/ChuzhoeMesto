package main

import (
	"context"
	"log"
	"time"

	"chuzhoe-mesto/backend/internal/app"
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
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	if err = store.Initialize(ctx); err != nil {
		log.Fatal("private bucket initialization failed")
	}
	log.Print("private storage initialized")
}
