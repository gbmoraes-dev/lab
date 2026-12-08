package main

import (
	"context"
	"os"
	"os/signal"
	"syscall"
	"time"
	"worker/internal/logger"
	"worker/internal/orchestrator"
)

func main() {
	cfg := orchestrator.LoadConfig()

	if len(os.Args) > 1 {
		command := os.Args[1]
		if command != "up" && command != "down" {
			panic("unknown command: " + command)
		}
		if err := orchestrator.SetEnabled(cfg.EquipmentsFile, command == "up"); err != nil {
			panic(err)
		}
		return
	}

	base, err := logger.New(cfg.LogFile)
	if err != nil {
		panic(err)
	}

	log := base.With(
		"equipments_file", cfg.EquipmentsFile,
		"interval", cfg.Interval.String(),
	)

	client, err := orchestrator.NewClient()
	if err != nil {
		panic(err)
	}

	orch := orchestrator.Orchestrator{
		EquipmentsFile: cfg.EquipmentsFile,
		TemplateFile:   cfg.TemplateFile,
		Log:            log,
		Client:         client,
	}

	ctx, cancel := signal.NotifyContext(context.Background(), syscall.SIGTERM, os.Interrupt)
	defer cancel()

	summary := []any{"event", "started"}
	if enabled, disabled, err := orchestrator.Summary(cfg.EquipmentsFile); err == nil {
		summary = append(summary, "enabled", enabled, "disabled", disabled)
	}
	log.Info("orchestrator started", summary...)

	ticker := time.Tick(cfg.Interval)

	for {
		if err := orch.Reconcile(ctx); err != nil && ctx.Err() == nil {
			log.Error("reconcile failed", "event", "failed", "error", err.Error())
		}

		select {
		case <-ticker:
		case <-ctx.Done():
			log.Info("orchestrator stopped", "event", "stopped")
			return
		}
	}
}
