package config

import (
	"log"

	"github.com/joho/godotenv"
	"github.com/kelseyhightower/envconfig"
)

type Config struct {
	PostgresUrl   string `envconfig:"ZETTRACK_SERVICE_POSTGRES_URL" required:"true"`
	MailerPort    int    `envconfig:"ZETTRACK_MAILER_PORT" default:"50051"`
	ExtractorPort int    `envconfig:"ZETTRACK_EXTRACTOR_PORT" default:"50052"`
	PromptPort    int    `envconfig:"ZETTRACK_PROMPT_PORT" default:"50053"`
}

func Load() *Config {
	_ = godotenv.Load()

	var cfg Config
	if err := envconfig.Process("", &cfg); err != nil {
		log.Fatalf("Failed to process env var: %v", err)
	}

	return &cfg
}
