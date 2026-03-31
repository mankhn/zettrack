package main

import (
	"context"
	"fmt"
	"log"
	"os/signal"
	"syscall"

	"github.com/mankhn/zettrack/modules/service/config"
	application "github.com/mankhn/zettrack/modules/service/internal/app"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	cfg := config.Load()

	app, err := application.New(ctx, *cfg)
	if err != nil {
		log.Fatalf("Failed to create app: %v\n", err)
	}

	// Start server in a goroutine
	go func() {
		if err := app.Start(); err != nil {
			log.Printf("Server error: %v\n", err)
		}
	}()

	// Block until signal received
	<-ctx.Done()
	fmt.Println("\nShutting down gracefully...")

	if err := app.Shutdown(); err != nil {
		log.Fatalf("Shutdown error: %v\n", err)
	}

	fmt.Println("Server stopped")
}
