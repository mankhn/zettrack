package config

import (
	"log"

	"github.com/kelseyhightower/envconfig"
)

type Config struct {
	Port      int    `envconfig:"PORT" default:"50053"`
	OpenAIKey string `envconfig:"OPENAI_API_KEY" required:"true"`
}

func Load() *Config {
	var cfg Config
	if err := envconfig.Process("ZETTRACK_PROMPT", &cfg); err != nil {
		log.Fatalf("Failed to process env var: %v", err)
	}

	return &cfg
}
