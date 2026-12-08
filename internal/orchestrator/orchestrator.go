package orchestrator

import (
	"log/slog"
	"os"
	"strings"
)

type Orchestrator struct {
	EquipmentsFile string
	TemplateFile   string
	Log            *slog.Logger
}

func (o Orchestrator) Reconcile() error {
	workers, err := Load(o.EquipmentsFile)
	if err != nil {
		return err
	}

	current, err := deployments()
	if err != nil {
		return err
	}

	if err := o.apply(workers, current); err != nil {
		return err
	}

	return o.prune(workers, current)
}

func deployments() (map[string]string, error) {
	output, err := kubectl("", "get", "deployments", "-l", "app=test-worker",
		"-o", `jsonpath={range .items[*]}{.metadata.name}={.spec.replicas}{"\n"}{end}`)
	if err != nil {
		return nil, err
	}

	current := map[string]string{}
	for line := range strings.FieldsSeq(output) {
		name, replicas, _ := strings.Cut(line, "=")
		current[name] = replicas
	}

	return current, nil
}

func (o Orchestrator) apply(workers []Worker, current map[string]string) error {
	template, err := os.ReadFile(o.TemplateFile)
	if err != nil {
		return err
	}

	for _, w := range workers {
		output, err := kubectl(render(string(template), w), "apply", "-f", "-")
		if err != nil {
			return err
		}
		if strings.HasSuffix(output, "unchanged") {
			continue
		}

		before, exists := current[w.deployment()]
		exists = exists && !strings.HasSuffix(output, "created")
		event := change(before, exists, w.replicas())
		o.Log.Info("worker "+event, "event", event, "equipment_id", w.Equipment)
	}

	return nil
}

func change(before string, exists bool, after string) string {
	switch {
	case after == "0" && (!exists || before != "0"):
		return "disabled"
	case !exists:
		return "created"
	case before == "0" && after != "0":
		return "enabled"
	default:
		return "updated"
	}
}

func (o Orchestrator) prune(workers []Worker, current map[string]string) error {
	wanted := map[string]bool{}
	for _, w := range workers {
		wanted[w.deployment()] = true
	}

	for name := range current {
		if wanted[name] {
			continue
		}

		if _, err := kubectl("", "delete", "deployment", name); err != nil {
			return err
		}
		o.Log.Info("worker removed", "event", "removed", "equipment_id", strings.TrimPrefix(name, "worker-"))
	}

	return nil
}

func render(template string, w Worker) string {
	return strings.NewReplacer("${EQUIPMENT}", w.Equipment, "${INTERVAL}", w.Interval, "${REPLICAS}", w.replicas()).Replace(template)
}
