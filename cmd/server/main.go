package main

import (
	"log"

	"mailtruck/internal/app"
	"mailtruck/internal/config"
	"mailtruck/internal/repository"
	"mailtruck/internal/service"
)

func main() {
	cfg := config.Load()

	store, err := repository.NewMongoStore(cfg)
	if err != nil {
		log.Fatalf("load store: %v", err)
	}
	defer func() {
		if err := store.Close(); err != nil {
			log.Printf("close store: %v", err)
		}
	}()

	tracker := service.NewTrackerService(store, service.NewGmailSender(cfg), cfg.BaseURL)
	server := app.NewHTTPServer(cfg, tracker)

	log.Printf("mailtruck server listening on %s", cfg.ServerAddress)
	if err := server.Listen(cfg.ServerAddress); err != nil {
		log.Fatalf("server stopped: %v", err)
	}
}
