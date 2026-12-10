package orchestrator

import (
	"errors"
	"fmt"
	"time"
	"worker/internal/env"
)

type Config struct {
	APIURL       string
	Token        string
	TemplateFile string
	Addr         string
	Interval     time.Duration
}

func LoadConfig() (Config, error) {
	interval, err := time.ParseDuration(env.Get("RECONCILE_INTERVAL", "3s"))
	if err != nil || interval <= 0 {
		return Config{}, fmt.Errorf("invalid RECONCILE_INTERVAL: %v", err)
	}

	cfg := Config{
		APIURL:       env.Get("API_URL", "http://localhost:8080"),
		Token:        env.Get("ORCHESTRATOR_TOKEN", ""),
		TemplateFile: env.Get("TEMPLATE_FILE", "k8s/workers/worker.template.yaml"),
		Addr:         env.Get("ORCHESTRATOR_ADDR", ":8081"),
		Interval:     interval,
	}
	if cfg.Token == "" {
		return Config{}, errors.New("ORCHESTRATOR_TOKEN is required")
	}

	return cfg, nil
}
