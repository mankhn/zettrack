package app

import (
	"context"
	"fmt"
	"net/http"

	mailer "github.com/mankhn/subx/modules/mailer/client"
	"github.com/mankhn/subx/modules/service/config"
	"github.com/mankhn/subx/modules/service/internal/handlers"
	"github.com/mankhn/subx/modules/service/internal/middleware"
	"github.com/mankhn/subx/modules/service/internal/repository"
	"github.com/mankhn/subx/modules/service/internal/repository/postgres"
)

type App struct {
	Config           *config.Config
	RepoSubscription repository.RepoSubscription
	Server           *http.Server
}

func New(ctx context.Context, cfg config.Config) (*App, error) {
	repoSubscription, err := postgres.New(ctx, postgres.Config{
		Url: cfg.PostgresUrl,
	})
	if err != nil {
		return nil, err
	}

	mailClient, err := mailer.NewClient(cfg.MailServerUrl)
	if err != nil {
		fmt.Printf("%v\n", err)
		return nil, err
	}

	authMiddleware := middleware.RequireAuth(cfg.AppJwtSecret)

	mux := http.NewServeMux()
	// Public routes
	mux.HandleFunc("GET /status", handlers.HealthCheckHandler)
	mux.HandleFunc("POST /auth/request", handlers.CreateSendAuthHandler(ctx, &cfg, mailClient))
	mux.Handle("POST /subscriptions", authMiddleware(handlers.CreateAddSubscriptionHandler(ctx, repoSubscription)))
	mux.Handle("GET /subscriptions", authMiddleware(handlers.CreateGetAllSubscriptionHandler(ctx, repoSubscription)))
	mux.Handle("PUT /subscriptions/{id}", authMiddleware(handlers.CreateUpdateSubscriptionHandler(ctx, repoSubscription)))
	mux.Handle("DELETE /subscriptions/{id}", authMiddleware(handlers.CreateDeleteSubscriptionHandler(ctx, repoSubscription)))

	server := &http.Server{
		Addr:    cfg.AppHost,
		Handler: mux,
	}

	return &App{
		Config:           &cfg,
		RepoSubscription: repoSubscription,
		Server:           server,
	}, nil
}

func (app *App) Start() error {
	fmt.Printf("Starting server on %s\n", app.Config.AppHost)
	return app.Server.ListenAndServe()
}
