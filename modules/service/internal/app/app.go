package app

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"time"

	extractorv1 "github.com/mankhn/zettrack/modules/extractor/proto/gen"
	mailerv1 "github.com/mankhn/zettrack/modules/mailer/proto/gen"
	promptv1 "github.com/mankhn/zettrack/modules/prompt/proto/gen"

	"github.com/mankhn/zettrack/modules/service/config"
	"github.com/mankhn/zettrack/modules/service/internal/handlers"
	"github.com/mankhn/zettrack/modules/service/internal/middleware"
	"github.com/mankhn/zettrack/pkg/repository/postgres"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
)

type App struct {
	Config        *config.Config
	Server        *http.Server
	cancelBaseCtx context.CancelFunc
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

	// Prompt Client
	var promptConn *grpc.ClientConn
	if promptConn, err = grpc.NewClient(cfg.PromptServerUrl, grpc.WithTransportCredentials(insecure.NewCredentials())); err != nil {
		return nil, err
	}
	promptClient := promptv1.NewPromptServiceClient(promptConn)

	// Extractor Client
	var extractorConn *grpc.ClientConn
	if extractorConn, err = grpc.NewClient(cfg.ExtractorServerUrl, grpc.WithTransportCredentials(insecure.NewCredentials())); err != nil {
		return nil, err
	}
	extractorClient := extractorv1.NewExtractorServiceClient(extractorConn)

	// Auth Wrapper
	requireAuth := middleware.RequireAuth(cfg.AppJwtSecret)

	mux := http.NewServeMux()
	mux.HandleFunc("GET /status", handlers.HealthCheckHandler)
	mux.HandleFunc("POST /auth/request", handlers.CreateSendAuthHandler(&cfg, &mailClient))
	mux.Handle("GET /auth/refresh", requireAuth(handlers.CreateRefreshAuthHandler(&cfg)))
	mux.Handle("POST /execute", requireAuth(handlers.CreateExecuteHandler(handlers.ExecuteDeps{
		Config:    &cfg,
		Prompt:    promptClient,
		Extractor: extractorClient,
	})))
	mux.Handle("POST /subscriptions", requireAuth(handlers.CreateAddSubscriptionHandler(&cfg, repo)))
	mux.Handle("GET /subscriptions", requireAuth(handlers.CreateGetAllSubscriptionHandler(&cfg, repo)))
	mux.Handle("PUT /subscriptions/{id}", requireAuth(handlers.CreateUpdateSubscriptionHandler(&cfg, repo)))
	mux.Handle("DELETE /subscriptions/{id}", requireAuth(handlers.CreateDeleteSubscriptionHandler(&cfg, repo)))

	// BaseContext for requests — independent from the signal context
	// so in-flight requests are NOT cancelled when shutdown begins.
	baseCtx, cancelBaseCtx := context.WithCancel(context.Background())

	return &App{
		Config:        &cfg,
		cancelBaseCtx: cancelBaseCtx,
		Server: &http.Server{
			Addr:    cfg.AppPort,
			Handler: mux,
			BaseContext: func(_ net.Listener) context.Context {
				return baseCtx
			},
		},
	}, nil
}

func (app *App) Start() error {
	fmt.Printf("Starting server on %s\n", app.Config.AppPort)
	return app.Server.ListenAndServe()
}

func (app *App) Shutdown() error {
	// Give in-flight requests 10 seconds to complete
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	err := app.Server.Shutdown(ctx)

	// Cancel the base context after all requests have drained
	app.cancelBaseCtx()

	return err
}
