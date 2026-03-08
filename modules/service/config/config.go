package config

import (
	"log"

	"github.com/joho/godotenv"
	"github.com/kelseyhightower/envconfig"
)

type Config struct {
	AppHost       string `envconfig:"APP_HOST" default:":3000"`
	PostgresUrl   string `envconfig:"POSTGRES_URL" required:"true"`
	MailServerUrl string `envconfig:"MAIL_SERVER_URL" required:"true"`
	AppJwtSecret  string `envconfig:"JWT_SECRET" required:"true"`
}

func Load() *Config {
	_ = godotenv.Load()

	var cfg Config
	if err := envconfig.Process("ZETTRACK_SERVICE", &cfg); err != nil {
		log.Fatalf("Failed to load config: %v\n", err)
	}

	return &cfg
}
