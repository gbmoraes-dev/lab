package orchestrator

import (
	"encoding/json"
	"fmt"
	"os"
	"regexp"
	"strings"
	"time"
)

type Worker struct {
	Equipment string `json:"equipment"`
	Interval  string `json:"interval"`
	Enabled   *bool  `json:"enabled"`
}

func (w Worker) deployment() string {
	return "worker-" + w.Equipment
}

func (w Worker) Active() bool {
	return w.Enabled == nil || *w.Enabled
}

func (w Worker) replicas() string {
	if !w.Active() {
		return "0"
	}

	return "1"
}

var validName = regexp.MustCompile(`^[a-z0-9]([-a-z0-9]{0,40}[a-z0-9])?$`)

func Load(path string) ([]Worker, error) {
	content, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}

	var workers []Worker
	if err := json.Unmarshal(content, &workers); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	if workers == nil {
		return nil, fmt.Errorf("%s: expected a list, use [] to stop every worker", path)
	}

	for i, w := range workers {
		if !validName.MatchString(w.Equipment) {
			return nil, fmt.Errorf("%s: invalid equipment %q", path, w.Equipment)
		}
		if w.Interval == "" {
			workers[i].Interval = "5s"
		} else if d, err := time.ParseDuration(w.Interval); err != nil || d <= 0 {
			return nil, fmt.Errorf("%s: invalid interval %q", path, w.Interval)
		}
	}

	return workers, nil
}

func Summary(path string) (enabled, disabled int, err error) {
	workers, err := Load(path)
	if err != nil {
		return 0, 0, err
	}

	for _, w := range workers {
		if w.replicas() == "0" {
			disabled++
		} else {
			enabled++
		}
	}

	return enabled, disabled, nil
}

func SetEnabled(path string, enabled bool) error {
	workers, err := Load(path)
	if err != nil {
		return err
	}

	for i := range workers {
		workers[i].Enabled = &enabled
	}

	return Save(path, workers)
}

func Save(path string, workers []Worker) error {
	lines := make([]string, len(workers))
	for i, w := range workers {
		line, err := json.Marshal(w)
		if err != nil {
			return err
		}
		lines[i] = "  " + string(line)
	}

	content := "[\n" + strings.Join(lines, ",\n") + "\n]\n"

	temp := path + ".tmp"
	if err := os.WriteFile(temp, []byte(content), 0o644); err != nil {
		return err
	}

	return os.Rename(temp, path)
}
