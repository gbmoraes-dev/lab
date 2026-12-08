package orchestrator

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"strconv"
	"strings"

	appsv1 "k8s.io/api/apps/v1"
	"k8s.io/apimachinery/pkg/api/equality"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	appsv1ac "k8s.io/client-go/applyconfigurations/apps/v1"
	"k8s.io/client-go/kubernetes"
	"sigs.k8s.io/yaml"
)

type Orchestrator struct {
	EquipmentsFile string
	TemplateFile   string
	Log            *slog.Logger
	Client         kubernetes.Interface
}

func (o Orchestrator) Reconcile(ctx context.Context) error {
	workers, err := Load(o.EquipmentsFile)
	if err != nil {
		return err
	}

	current, err := o.deployments(ctx)
	if err != nil {
		return err
	}

	if err := o.apply(ctx, workers, current); err != nil {
		return err
	}

	return o.prune(ctx, workers, current)
}

func (o Orchestrator) deployments(ctx context.Context) (map[string]appsv1.Deployment, error) {
	list, err := o.Client.AppsV1().Deployments(namespace).List(ctx, metav1.ListOptions{LabelSelector: selector})
	if err != nil {
		return nil, err
	}

	current := map[string]appsv1.Deployment{}
	for _, d := range list.Items {
		current[d.Name] = d
	}

	return current, nil
}

func (o Orchestrator) apply(ctx context.Context, workers []Worker, current map[string]appsv1.Deployment) error {
	template, err := os.ReadFile(o.TemplateFile)
	if err != nil {
		return err
	}

	for _, w := range workers {
		var desired appsv1ac.DeploymentApplyConfiguration
		if err := yaml.UnmarshalStrict([]byte(render(string(template), w)), &desired); err != nil {
			return fmt.Errorf("%s: %w", o.TemplateFile, err)
		}

		desired.WithNamespace(namespace)

		before, exists := current[w.deployment()]
		replicas := ""
		if exists {
			owned, err := appsv1ac.ExtractDeployment(&before, fieldManager)
			if err != nil {
				return err
			}
			if equality.Semantic.DeepEqual(owned, &desired) {
				continue
			}
			replicas = strconv.Itoa(int(*before.Spec.Replicas))
		}

		result, err := o.Client.AppsV1().Deployments(namespace).Apply(ctx, &desired,
			metav1.ApplyOptions{FieldManager: fieldManager, Force: true})
		if err != nil {
			return err
		}

		if exists && result.Generation == before.Generation {
			continue
		}

		event := change(replicas, exists, w.replicas())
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

func (o Orchestrator) prune(ctx context.Context, workers []Worker, current map[string]appsv1.Deployment) error {
	wanted := map[string]bool{}
	for _, w := range workers {
		wanted[w.deployment()] = true
	}

	for name := range current {
		if wanted[name] {
			continue
		}

		propagation := metav1.DeletePropagationBackground
		err := o.Client.AppsV1().Deployments(namespace).Delete(ctx, name,
			metav1.DeleteOptions{PropagationPolicy: &propagation})
		if apierrors.IsNotFound(err) {
			continue
		}
		if err != nil {
			return err
		}
		o.Log.Info("worker removed", "event", "removed", "equipment_id", strings.TrimPrefix(name, "worker-"))
	}

	return nil
}

func render(template string, w Worker) string {
	return strings.NewReplacer("${EQUIPMENT}", w.Equipment, "${INTERVAL}", w.Interval, "${REPLICAS}", w.replicas()).Replace(template)
}
