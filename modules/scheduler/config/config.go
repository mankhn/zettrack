package config

import (
	"log"
	"time"

	"github.com/joho/godotenv"
	"github.com/kelseyhightower/envconfig"
)

type Config struct {
	SqlitePath         string        `envconfig:"SQLITE_PATH" default:"./data/zettrack.db"`
	MailServerUrl      string        `envconfig:"MAIL_SERVER_URL" required:"true"`
	PromptServerUrl    string        `envconfig:"PROMPT_SERVER_URL" required:"true"`
	ExtractorServerUrl string        `envconfig:"EXTRACTOR_SERVER_URL" required:"true"`
	TickInterval       time.Duration `envconfig:"TICK_INTERVAL" default:"10m"`
}

func Load() *Config {
	_ = godotenv.Load()

	var cfg Config
	if err := envconfig.Process("ZETTRACK_SCHEDULER", &cfg); err != nil {
		log.Fatalf("Failed to load config: %v\n", err)
	}

	return &cfg
}
