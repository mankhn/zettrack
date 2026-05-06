package app

import (
	"context"
	"log"
	"time"

	extractorv1 "github.com/mankhn/zettrack/modules/extractor/proto/gen"
	mailerv1 "github.com/mankhn/zettrack/modules/mailer/proto/gen"
	promptv1 "github.com/mankhn/zettrack/modules/prompt/proto/gen"

	"github.com/mankhn/zettrack/modules/scheduler/config"
	"github.com/mankhn/zettrack/pkg/repository"
	"github.com/mankhn/zettrack/pkg/repository/sqlite"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
)

type App struct {
	Config    *config.Config
	mailer    mailerv1.MailerServiceClient
	prompt    promptv1.PromptServiceClient
	extractor extractorv1.ExtractorServiceClient
	repo      repository.RepoTracker
}

// extractResult carries a tracker and its extracted HTML to the next pipeline stage.
type extractResult struct {
	sub  repository.Tracker
	html string
}

// promptResult carries a tracker and the AI-generated summary to the email stage.
type promptResult struct {
	sub    repository.Tracker
	result string
}

func New(ctx context.Context, cfg config.Config) (*App, error) {
	repo, err := sqlite.New(ctx, sqlite.Config{Path: cfg.SqlitePath})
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

	return &App{
		Config:    &cfg,
		mailer:    mailClient,
		prompt:    promptClient,
		extractor: extractorClient,
		repo:      repo,
	}, nil
}

// Run starts the periodic scheduler loop. It blocks until the context is cancelled.
func (a *App) Run(ctx context.Context) {
	ticker := time.NewTicker(a.Config.TickInterval)
	defer ticker.Stop()

	log.Printf("scheduler tick interval: %s", a.Config.TickInterval)

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			a.processDue(ctx)
		}
	}
}

// processDue fetches all due trackers (only those with status='Enabled')
// and runs them through a 3-stage channel pipeline: extract → prompt → email.
func (a *App) processDue(ctx context.Context) {
	// GetDue only returns enabled trackers that are due for execution
	subs, err := a.repo.GetDue(ctx)
	if err != nil {
		log.Printf("failed to get due trackers: %v", err)
		return
	}

	if len(subs) == 0 {
		return
	}

	log.Printf("processing %d due tracker(s)", len(subs))

	extractCh := make(chan extractResult)
	promptCh := make(chan promptResult)
	done := make(chan struct{})

	// Stage 1: Extract HTML from the tracker URL.
	go func() {
		defer close(extractCh)
		for _, sub := range subs {
			if ctx.Err() != nil {
				return
			}

			// Use a per-tracker timeout so one slow/failed site cannot block
			// or cascade failures to the remaining trackers in the batch.
			extractCtx, extractCancel := context.WithTimeout(ctx, 5*time.Minute)
			resp, err := a.extractor.Extract(extractCtx, &extractorv1.ExtractRequest{
				Url: sub.URL,
			})
			extractCancel()
			if err != nil {
				log.Printf("[extract] sub %s failed: %v", sub.ID, err)
				if merr := a.repo.MarkExecuted(ctx, sub.ID); merr != nil {
					log.Printf("[mark] sub %s failed: %v", sub.ID, merr)
				}
				continue
			}

			extractCh <- extractResult{sub: sub, html: resp.GetHtml()}
		}
	}()

	// Stage 2: Process extracted HTML with the AI prompt.
	go func() {
		defer close(promptCh)
		for er := range extractCh {
			if ctx.Err() != nil {
				return
			}

			resp, err := a.prompt.Process(ctx, &promptv1.ProcessRequest{
				Text:       er.html,
				PromptText: er.sub.Prompt,
			})
			if err != nil {
				log.Printf("[prompt] sub %s failed: %v", er.sub.ID, err)
				if merr := a.repo.MarkExecuted(ctx, er.sub.ID); merr != nil {
					log.Printf("[mark] sub %s failed: %v", er.sub.ID, merr)
				}
				continue
			}

			promptCh <- promptResult{sub: er.sub, result: resp.GetResult()}
		}
	}()

	// Stage 3: Send the result via email and mark the tracker as executed.
	go func() {
		defer close(done)
		for pr := range promptCh {
			if ctx.Err() != nil {
				return
			}

			// Skip sending email if there's no data
			if pr.result == "" {
				log.Printf("[skip] sub %s has no data, skipping email", pr.sub.ID)
				if merr := a.repo.MarkExecuted(ctx, pr.sub.ID); merr != nil {
					log.Printf("[mark] sub %s failed: %v", pr.sub.ID, merr)
				}
				continue
			}

			_, err := a.mailer.SendEmail(ctx, &mailerv1.SendEmailRequest{
				Emails: []*mailerv1.EmailAddress{
					{Email: pr.sub.Email, Type: mailerv1.EmailType_TO},
				},
				Template: "Tracker",
				Data: map[string]string{
					"url":        pr.sub.URL,
					"promptText": pr.sub.Prompt,
					"body":       pr.result,
				},
			})
			if err != nil {
				log.Printf("[email] sub %s failed: %v", pr.sub.ID, err)
				continue
			}

			if err := a.repo.MarkExecuted(ctx, pr.sub.ID); err != nil {
				log.Printf("[mark] sub %s failed: %v", pr.sub.ID, err)
				continue
			}

			log.Printf("[done] sub %s for %s", pr.sub.ID, pr.sub.Email)
		}
	}()

	<-done
}
