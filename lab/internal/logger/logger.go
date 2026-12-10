package logger

import (
	"io"
	"log/slog"
	"os"
	"path/filepath"
)

func New(path string) (*slog.Logger, error) {
	if path == "" {
		return newJSON(os.Stdout), nil
	}

	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return nil, err
	}

	file, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return nil, err
	}

	return newJSON(io.MultiWriter(os.Stdout, file)), nil
}

func newJSON(out io.Writer) *slog.Logger {
	return slog.New(slog.NewJSONHandler(out, &slog.HandlerOptions{
		Level: slog.LevelInfo,
	}))
}
