package app

import (
	config "github.com/mankhn/zettrack/modules/executer/config"
	extractorv1 "github.com/mankhn/zettrack/modules/extractor/proto/gen"
	mailerv1 "github.com/mankhn/zettrack/modules/mailer/proto/gen"
	promptv1 "github.com/mankhn/zettrack/modules/prompt/proto/gen"
	"github.com/mankhn/zettrack/pkg/repository"
)

type App struct {
	repo            repository.RepoSubscription
	mailClient      mailerv1.MailerServiceClient
	extractorClient extractorv1.ExtractorServiceClient
	promptClient    promptv1.PromptServiceClient
}

func NewApp(cfg *config.Config) *App {

	return &App{}
}

func (app *App) Run() {

}
