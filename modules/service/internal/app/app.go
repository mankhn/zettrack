package app

import (
	"context"
	"fmt"
	"net/http"

	mailer "github.com/mankhn/subx/modules/mailer/client"
	"github.com/mankhn/subx/modules/service/config"
	"github.com/mankhn/subx/modules/service/internal/handlers"
	"github.com/mankhn/subx/modules/service/internal/middleware"
	"github.com/mankhn/subx/modules/service/internal/repository/postgres"
)

type App struct {
	Config *config.Config
	Server *http.Server
}

func New(ctx context.Context, cfg config.Config) (*App, error) {
	repo, err := postgres.New(ctx, postgres.Config{Url: cfg.PostgresUrl})
	if err != nil {
		return nil, err
	}

	mailClient, err := mailer.NewClient(cfg.MailServerUrl)
	if err != nil {
		return nil, err
	}

	authMiddleware := middleware.RequireAuth(cfg.AppJwtSecret)

	mux := http.NewServeMux()
	mux.HandleFunc("GET /status", handlers.HealthCheckHandler)
	mux.HandleFunc("POST /auth/request", handlers.CreateSendAuthHandler(ctx, &cfg, mailClient))
	mux.Handle("GET /auth/refresh", authMiddleware(handlers.CreateRefreshAuthHandler(ctx, &cfg)))
	mux.Handle("POST /subscriptions", authMiddleware(handlers.CreateAddSubscriptionHandler(ctx, repo)))
	mux.Handle("GET /subscriptions", authMiddleware(handlers.CreateGetAllSubscriptionHandler(ctx, repo)))
	mux.Handle("PUT /subscriptions/{id}", authMiddleware(handlers.CreateUpdateSubscriptionHandler(ctx, repo)))
	mux.Handle("DELETE /subscriptions/{id}", authMiddleware(handlers.CreateDeleteSubscriptionHandler(ctx, repo)))

	return &App{
		Config: &cfg,
		Server: &http.Server{
			Addr:    cfg.AppHost,
			Handler: mux,
		},
	}, nil
}

func (app *App) Start() error {
	fmt.Printf("Starting server on %s\n", app.Config.AppHost)
	return app.Server.ListenAndServe()
}
