// Command linkwatch checks a list of web pages on a schedule and serves the
// latest results over a small HTTP API.
package main

import (
	"context"
	"flag"
	"log"
	"os"
	"os/signal"
	"syscall"
)

func main() {
	configPath := flag.String("config", "linkwatch.yaml", "path to the YAML config file")
	flag.Parse()

	cfg, err := loadConfig(*configPath)
	if err != nil {
		log.Fatalf("config: %v", err)
	}

	secret := os.Getenv("LINKWATCH_JWT_SECRET")
	if secret == "" {
		log.Fatal("LINKWATCH_JWT_SECRET is not set")
	}

	store := NewStore()
	for _, t := range cfg.Targets {
		store.AddTarget(t)
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	checker := NewChecker(cfg.Timeout, store)
	go checker.Run(ctx, cfg.Interval)

	router := NewRouter(store, checker, []byte(secret), cfg.ExportDir)
	log.Printf("linkwatch: %d targets every %s, listening on %s", len(cfg.Targets), cfg.Interval, cfg.Listen)
	if err := router.Run(cfg.Listen); err != nil {
		log.Fatal(err)
	}
}
