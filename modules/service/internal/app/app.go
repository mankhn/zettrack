package app

import (
	"context"
	"fmt"
	"net/http"

	mailerv1 "github.com/mankhn/zettrack/modules/mailer/proto/gen"

	"github.com/mankhn/zettrack/modules/service/config"
	"github.com/mankhn/zettrack/modules/service/internal/handlers"
	"github.com/mankhn/zettrack/modules/service/internal/middleware"
	"github.com/mankhn/zettrack/modules/service/internal/repository/postgres"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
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

	// Mail Connections
	var mailConn *grpc.ClientConn
	if mailConn, err = grpc.NewClient(cfg.MailServerUrl, grpc.WithTransportCredentials(insecure.NewCredentials())); err != nil {
		return nil, err
	}
	mailClient := mailerv1.NewMailerServiceClient(mailConn)

	// Auth Wrapper
	requireAuth := middleware.RequireAuth(cfg.AppJwtSecret)

	mux := http.NewServeMux()
	mux.HandleFunc("GET /status", handlers.HealthCheckHandler)
	mux.HandleFunc("POST /auth/request", handlers.CreateSendAuthHandler(ctx, &cfg, &mailClient))
	mux.Handle("GET /auth/refresh", requireAuth(handlers.CreateRefreshAuthHandler(ctx, &cfg)))
	mux.Handle("POST /subscriptions", requireAuth(handlers.CreateAddSubscriptionHandler(ctx, repo)))
	mux.Handle("GET /subscriptions", requireAuth(handlers.CreateGetAllSubscriptionHandler(ctx, repo)))
	mux.Handle("PUT /subscriptions/{id}", requireAuth(handlers.CreateUpdateSubscriptionHandler(ctx, repo)))
	mux.Handle("DELETE /subscriptions/{id}", requireAuth(handlers.CreateDeleteSubscriptionHandler(ctx, repo)))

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
