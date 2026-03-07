package config

import (
	"log"

	"github.com/kelseyhightower/envconfig"
)

type Config struct {
	AppPort string `envconfig:"APP_PORT" default:"50051"`
}

func Load() *Config {
	var cfg Config
	if err := envconfig.Process("SUBX_EXTRACTOR", &cfg); err != nil {
		log.Println(err)
		return nil
	}

	return &cfg
}
