package main

import (
	"context"
	"os"
	"os/signal"
	"syscall"
	"time"
	"uuid"
	"worker/internal/logger"
	"worker/internal/worker"
)

func main() {
	cfg := worker.LoadConfig()

	base, err := logger.New(cfg.LogFile)
	if err != nil {
		panic(err)
	}

	log := base.With(
		"worker_id", uuid.New().String(),
		"equipment_id", cfg.EquipmentID,
		"interval", cfg.Interval.String(),
		"fail_after", cfg.FailAfter.String(),
		"startup_delay", cfg.StartupDelay.String(),
	)

	time.Sleep(cfg.StartupDelay)
	start := time.Now()
	log.Info("worker started with the provided parameters", "event", "started")

	ctx, cancel := signal.NotifyContext(context.Background(), syscall.SIGTERM, os.Interrupt)
	defer cancel()

	var fail <-chan time.Time
	if cfg.FailAfter > 0 {
		fail = time.After(cfg.FailAfter)
	}

	ticker := time.Tick(cfg.Interval)

	for {
		select {
		case <-ticker:
			log.Info("worker is running",
				"event", "heartbeat",
				"uptime", time.Since(start).Round(time.Second).String(),
			)
		case <-fail:
			log.Error("worker failed on purpose",
				"event", "failed",
				"uptime", time.Since(start).Round(time.Second).String(),
			)
			os.Exit(1)
		case <-ctx.Done():
			log.Info("worker stopped",
				"event", "stopped",
				"uptime", time.Since(start).Round(time.Second).String(),
			)
			return
		}
	}
}
