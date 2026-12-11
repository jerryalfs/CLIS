// Command cils runs the Customer Identity and Lifecycle Sync service.
//
//	go run ./cmd/cils -config config/development.json
//
// With store.driver "memory" it needs nothing else; with "postgres" build with -tags postgres
// and start the database first (docker compose up -d).
package main

import (
	"context"
	"flag"
	"log/slog"
	"os"
	"os/signal"
	"syscall"

	"github.com/jery/cils/internal/app"
	"github.com/jery/cils/internal/config"
)

func main() {
	defaultConfig := os.Getenv("CILS_CONFIG")
	if defaultConfig == "" {
		defaultConfig = "config/development.json"
	}
	configPath := flag.String("config", defaultConfig, "path to the JSON config file")
	flag.Parse()

	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	cfg, err := config.Load(*configPath)
	if err != nil {
		logger.Error("config", "error", err)
		os.Exit(1)
	}
	// The process context: cancelled on Ctrl-C or SIGTERM. Every request and job context in the
	// service derives from it, so shutdown reaches all in-flight work.
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	application, err := app.New(ctx, cfg, logger)
	if err != nil {
		logger.Error("start", "error", err)
		os.Exit(1)
	}
	if err := application.Run(ctx); err != nil {
		logger.Error("stopped with error", "error", err)
		os.Exit(1)
	}
}
