package api

import (
	"errors"
	"worker/internal/env"
)

type Config struct {
	Addr        string
	DatabaseURL string
	Token       string
	LogsURL     string
}

func LoadConfig() (Config, error) {
	cfg := Config{
		Addr:        env.Get("API_ADDR", ":8080"),
		DatabaseURL: env.Get("DATABASE_URL", ""),
		Token:       env.Get("ORCHESTRATOR_TOKEN", ""),
		LogsURL:     env.Get("ORCHESTRATOR_URL", "http://orchestrator:8081"),
	}

	if cfg.Token == "" {
		return Config{}, errors.New("ORCHESTRATOR_TOKEN is required")
	}

	return cfg, nil
}
