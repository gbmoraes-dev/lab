package main

import (
	"context"
	"net/http"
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

	ctx, cancel := signal.NotifyContext(context.Background(), syscall.SIGTERM, os.Interrupt)
	defer cancel()

	health := worker.NewHealth(cfg.Interval)
	if cfg.HealthAddr != "" {
		server := &http.Server{Addr: cfg.HealthAddr, Handler: health.Handler(), ReadHeaderTimeout: 5 * time.Second}
		go func() {
			if err := server.ListenAndServe(); err != nil {
				log.Error("health server failed", "event", "failed", "error", err.Error())
				os.Exit(1)
			}
		}()
	}

	select {
	case <-time.After(cfg.StartupDelay):
	case <-ctx.Done():
		log.Info("worker stopped before starting", "event", "stopped")
		return
	}

	start := time.Now()
	health.Beat()
	log.Info("worker started with the provided parameters", "event", "started")

	var fail <-chan time.Time
	if cfg.FailAfter > 0 {
		fail = time.After(cfg.FailAfter)
	}

	ticker := time.Tick(cfg.Interval)

	for {
		select {
		case <-ticker:
			health.Beat()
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
