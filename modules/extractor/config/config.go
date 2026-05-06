package config

import (
	"log"

	"github.com/kelseyhightower/envconfig"
)

type Config struct {
	Port            int    `envconfig:"PORT" default:"50052"`
	ChromePath      string `envconfig:"CHROME_PATH" default:""`
	FlareSolverrURL string `envconfig:"FLARESOLVERR_URL" default:"http://localhost:8191"`
}

func Load() *Config {
	var cfg Config
	if err := envconfig.Process("ZETTRACK_EXTRACTOR", &cfg); err != nil {
		log.Println(err)
		return nil
	}

	return &cfg
}
