package main

import (
	"context"
	"log"
	"os/signal"
	"syscall"

	"github.com/mankhn/zettrack/modules/scheduler/app"
	"github.com/mankhn/zettrack/modules/scheduler/config"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	cfg := config.Load()

	application, err := app.New(ctx, *cfg)
	if err != nil {
		log.Fatalf("failed to initialize app: %v", err)
	}

	log.Println("scheduler started")
	application.Run(ctx)
	log.Println("scheduler stopped")
}
