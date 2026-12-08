package orchestrator

import (
	"time"
	"worker/internal/env"
)

type Config struct {
	LogFile        string
	EquipmentsFile string
	TemplateFile   string
	Interval       time.Duration
}

func LoadConfig() Config {
	logFile := env.Get("ORCHESTRATOR_LOG_FILE", "logs/orchestrator.log")
	equipmentsFile := env.Get("EQUIPMENTS_FILE", "data/equipments.json")
	templateFile := env.Get("TEMPLATE_FILE", "k8s/worker.template.yaml")
	interval, _ := time.ParseDuration(env.Get("RECONCILE_INTERVAL", "3s"))

	return Config{
		LogFile:        logFile,
		EquipmentsFile: equipmentsFile,
		TemplateFile:   templateFile,
		Interval:       interval,
	}
}
