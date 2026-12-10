package worker

import (
	"time"
	"worker/internal/env"
)

type Config struct {
	LogFile      string
	EquipmentID  string
	Interval     time.Duration
	FailAfter    time.Duration
	StartupDelay time.Duration
	HealthAddr   string
}

func LoadConfig() Config {
	logFile := env.Get("WORKER_LOG_FILE", "logs/worker.log")
	equipmentID := env.Get("EQUIPMENT_ID", "psa-01")
	interval, _ := time.ParseDuration(env.Get("INTERVAL", "5s"))
	failAfter, _ := time.ParseDuration(env.Get("FAIL_AFTER", "0s"))
	startupDelay, _ := time.ParseDuration(env.Get("STARTUP_DELAY", "0s"))

	return Config{
		LogFile:      logFile,
		EquipmentID:  equipmentID,
		Interval:     interval,
		FailAfter:    failAfter,
		StartupDelay: startupDelay,
		HealthAddr:   env.Get("WORKER_HEALTH_ADDR", ""),
	}
}
