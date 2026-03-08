package main

import (
	"context"

	"github.com/mankhn/zettrack/modules/service/config"
	application "github.com/mankhn/zettrack/modules/service/internal/app"
)

func main() {
	ctx := context.Background()
	cfg := config.Load()

	// mail service

	app, err := application.New(ctx, *cfg)
	if err != nil {
		panic(err)
	}

	if err := app.Start(); err != nil {
		panic(err)
	}

}
