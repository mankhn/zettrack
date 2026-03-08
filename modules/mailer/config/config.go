package config

import (
	"log"

	"github.com/joho/godotenv"
	"github.com/kelseyhightower/envconfig"
)

type Config struct {
	Port     int    `envconfig:"PORT" default:"50051"`
	Host     string `envconfig:"SMTP_HOST" required:"true"`
	Username string `envconfig:"SMTP_USERNAME" required:"true"`
	Password string `envconfig:"SMTP_PASSWORD" required:"true"`
}

func Load() *Config {
	_ = godotenv.Load()

	var cfg Config
	if err := envconfig.Process("ZETTRACK_MAILER", &cfg); err != nil {
		log.Fatalf("Failed to process env var: %v", err)
	}

	return &cfg
}
