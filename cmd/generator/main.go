package main

import (
	"context"
	"math/rand/v2"
	"os"
	"os/signal"
	"syscall"
	"time"
	"worker/internal/generator"
	"worker/internal/logger"
	"worker/internal/orchestrator"
)

func main() {
	cfg := generator.LoadConfig()

	base, err := logger.New(cfg.LogFile)
	if err != nil {
		panic(err)
	}

	log := base.With(
		"seed", cfg.Seed,
		"steps", cfg.Steps,
		"interval", cfg.Interval.String(),
	)

	random := rand.New(rand.NewPCG(cfg.Seed, 0))

	ctx, cancel := signal.NotifyContext(context.Background(), syscall.SIGTERM, os.Interrupt)
	defer cancel()

	log.Info("generator started", "event", "started")

	for step := 1; step <= cfg.Steps; step++ {
		workers, err := orchestrator.Load(cfg.EquipmentsFile)
		if err != nil {
			panic(err)
		}

		changes := generator.Mutate(workers, random)

		if err := orchestrator.Save(cfg.EquipmentsFile, workers); err != nil {
			panic(err)
		}

		log.Info("input generated", "event", "generated", "step", step, "changes", changes)

		if step == cfg.Steps {
			break
		}

		select {
		case <-time.After(cfg.Interval):
		case <-ctx.Done():
			log.Info("generator stopped", "event", "stopped")
			return
		}
	}

	log.Info("generator finished", "event", "finished")
}
