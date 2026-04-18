package config

import (
	"log"

	"github.com/kelseyhightower/envconfig"
)

type Config struct {
	Port       int    `envconfig:"PORT" default:"50052"`
	ChromePath string `envconfig:"CHROME_PATH" default:""`
}

func Load() *Config {
	var cfg Config
	if err := envconfig.Process("ZETTRACK_EXTRACTOR", &cfg); err != nil {
		log.Println(err)
		return nil
	}

	return &cfg
}
