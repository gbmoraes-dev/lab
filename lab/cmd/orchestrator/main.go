package main

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"
	"worker/internal/logger"
	"worker/internal/orchestrator"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run() error {
	cfg, err := orchestrator.LoadConfig()
	if err != nil {
		return err
	}

	base, err := logger.New("")
	if err != nil {
		return err
	}

	log := base.With(
		"api_url", cfg.APIURL,
		"interval", cfg.Interval.String(),
	)

	client, err := orchestrator.NewClient()
	if err != nil {
		return err
	}

	orch := orchestrator.Orchestrator{
		Source:       orchestrator.NewAPISource(cfg.APIURL, cfg.Token),
		TemplateFile: cfg.TemplateFile,
		Log:          log,
		Client:       client,
	}

	ctx, cancel := signal.NotifyContext(context.Background(), syscall.SIGTERM, os.Interrupt)
	defer cancel()

	logs := &http.Server{
		Addr:              cfg.Addr,
		Handler:           orchestrator.LogServer{Client: client, Token: cfg.Token, Log: log}.Handler(),
		ReadHeaderTimeout: 5 * time.Second,
		BaseContext:       func(net.Listener) context.Context { return ctx },
	}
	go func() {
		if err := logs.ListenAndServe(); !errors.Is(err, http.ErrServerClosed) {
			log.Error("log server failed", "event", "failed", "error", err.Error())
			cancel()
		}
	}()

	log.Info("orchestrator started", "event", "started")

	ticker := time.Tick(cfg.Interval)

	for {
		if err := orch.Reconcile(ctx); err != nil && ctx.Err() == nil {
			log.Error("reconcile failed", "event", "failed", "error", err.Error())
		}

		select {
		case <-ticker:
		case <-ctx.Done():
			shutdown, stop := context.WithTimeout(context.Background(), 5*time.Second)
			defer stop()
			_ = logs.Shutdown(shutdown)
			log.Info("orchestrator stopped", "event", "stopped")
			return nil
		}
	}
}
