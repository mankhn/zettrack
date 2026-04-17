package config

import (
	"log"

	"github.com/joho/godotenv"
	"github.com/kelseyhightower/envconfig"
)

type Config struct {
	AppPort             string   `envconfig:"PORT" default:":3000"`
	SqlitePath          string   `envconfig:"SQLITE_PATH" default:"./data/zettrack.db"`
	MailServerUrl       string   `envconfig:"MAIL_SERVER_URL" required:"true"`
	PromptServerUrl     string   `envconfig:"PROMPT_SERVER_URL" required:"true"`
	ExtractorServerUrl  string   `envconfig:"EXTRACTOR_SERVER_URL" required:"true"`
	AppJwtSecret        string   `envconfig:"JWT_SECRET" required:"true"`
	AppJwtExpireSeconds string   `envconfig:"JWT_EXPIRE_SECONDS"`
	PremiumEmails       []string `envconfig:"PREMIUM_EMAILS"`
	DevMode             bool     `envconfig:"DEV_MODE" default:"false"`
}

func Load() *Config {
	_ = godotenv.Load()

	var cfg Config
	if err := envconfig.Process("ZETTRACK_SERVICE", &cfg); err != nil {
		log.Fatalf("Failed to load config: %v\n", err)
	}

	return &cfg
}
