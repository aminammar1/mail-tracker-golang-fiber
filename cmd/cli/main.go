package main

import (
	"log"

	"mailtruck/internal/cli"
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
	if err := cli.Run(cfg, tracker); err != nil {
		log.Fatal(err)
	}
}
