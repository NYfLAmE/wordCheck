package main

import (
	"log"

	"github.com/joho/godotenv"

	"wordRandomCheck/backend/internal/config"
	"wordRandomCheck/backend/internal/db"
	"wordRandomCheck/backend/internal/httpserver"
)

func main() {
	_ = godotenv.Load()
	cfg := config.Load()

	database, err := db.Open(cfg)
	if err != nil {
		log.Fatalf("db open: %v", err)
	}

	if err := db.AutoMigrate(database); err != nil {
		log.Fatalf("db migrate: %v", err)
	}

	r := httpserver.NewRouter(cfg, database)
	log.Printf("listening on %s", cfg.Addr)
	if err := r.Run(cfg.Addr); err != nil {
		log.Fatalf("server: %v", err)
	}
}

