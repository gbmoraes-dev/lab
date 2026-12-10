package main

import (
	"context"
	"fmt"
	"math/rand/v2"
	"os"
	"os/signal"
	"syscall"
	"time"
	"worker/internal/generator"
	"worker/internal/logger"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run() error {
	cfg := generator.LoadConfig()

	base, err := logger.New(cfg.LogFile)
	if err != nil {
		return err
	}

	log := base.With(
		"seed", cfg.Seed,
		"steps", cfg.Steps,
		"interval", cfg.Interval.String(),
	)

	random := rand.New(rand.NewPCG(cfg.Seed, 0))
	client := generator.NewClient(cfg.APIURL)

	ctx, cancel := signal.NotifyContext(context.Background(), syscall.SIGTERM, os.Interrupt)
	defer cancel()

	log.Info("generator started", "event", "started")

	for step := 1; step <= cfg.Steps; step++ {
		list, err := client.List(ctx)
		if err != nil {
			return err
		}

		changes := generator.Plan(list, random)
		descriptions := make([]string, len(changes))
		for i, change := range changes {
			if err := client.Apply(ctx, change); err != nil {
				return err
			}
			descriptions[i] = change.String()
		}

		log.Info("input generated", "event", "generated", "step", step, "changes", descriptions)

		if step == cfg.Steps {
			break
		}

		select {
		case <-time.After(cfg.Interval):
		case <-ctx.Done():
			log.Info("generator stopped", "event", "stopped")
			return nil
		}
	}

	log.Info("generator finished", "event", "finished")

	return nil
}
