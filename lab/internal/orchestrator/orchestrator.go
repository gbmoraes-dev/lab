package orchestrator

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"strings"
	"worker/internal/equipment"

	appsv1 "k8s.io/api/apps/v1"
	"k8s.io/apimachinery/pkg/api/equality"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	appsv1ac "k8s.io/client-go/applyconfigurations/apps/v1"
	"k8s.io/client-go/kubernetes"
	"sigs.k8s.io/yaml"
)

const deploymentPrefix = "worker-"

type Source interface {
	Desired(ctx context.Context) ([]equipment.Equipment, error)
	Report(ctx context.Context, reports []equipment.Report) error
}

type Orchestrator struct {
	Source       Source
	TemplateFile string
	Log          *slog.Logger
	Client       kubernetes.Interface
}

func (o Orchestrator) Reconcile(ctx context.Context) error {
	desired, err := o.Source.Desired(ctx)
	if err != nil {
		return fmt.Errorf("read desired state: %w", err)
	}
	for _, e := range desired {
		if err := e.Validate(); err != nil {
			return err
		}
	}

	current, err := o.deployments(ctx)
	if err != nil {
		return err
	}

	if err := o.apply(ctx, desired, current); err != nil {
		return err
	}

	if err := o.prune(ctx, desired, current); err != nil {
		return err
	}

	reports, err := o.observe(ctx, desired)
	if err != nil {
		return err
	}

	if err := o.Source.Report(ctx, reports); err != nil {
		return fmt.Errorf("report status: %w", err)
	}

	return nil
}

func (o Orchestrator) deployments(ctx context.Context) (map[string]appsv1.Deployment, error) {
	list, err := o.Client.AppsV1().Deployments(namespace).List(ctx, metav1.ListOptions{LabelSelector: selector})
	if err != nil {
		return nil, fmt.Errorf("list deployments: %w", err)
	}

	current := make(map[string]appsv1.Deployment, len(list.Items))
	for _, d := range list.Items {
		current[d.Name] = d
	}

	return current, nil
}

func (o Orchestrator) apply(ctx context.Context, desired []equipment.Equipment, current map[string]appsv1.Deployment) error {
	template, err := os.ReadFile(o.TemplateFile)
	if err != nil {
		return fmt.Errorf("read template: %w", err)
	}

	for _, e := range desired {
		var wanted appsv1ac.DeploymentApplyConfiguration
		if err := yaml.UnmarshalStrict([]byte(render(string(template), e)), &wanted); err != nil {
			return fmt.Errorf("%s: %w", o.TemplateFile, err)
		}
		wanted.WithNamespace(namespace)

		before, exists := current[deploymentPrefix+e.ID]
		if exists {
			owned, err := appsv1ac.ExtractDeployment(&before, fieldManager)
			if err != nil {
				return fmt.Errorf("extract %s: %w", before.Name, err)
			}
			if equality.Semantic.DeepEqual(owned, &wanted) {
				continue
			}
		}

		result, err := o.Client.AppsV1().Deployments(namespace).Apply(ctx, &wanted,
			metav1.ApplyOptions{FieldManager: fieldManager, Force: true})
		if err != nil {
			return fmt.Errorf("apply %s: %w", e.ID, err)
		}
		if exists && result.Generation == before.Generation {
			continue
		}

		event := change(before.Spec.Replicas, exists, replicas(e))
		o.Log.Info("worker "+event, "event", event, "equipment_id", e.ID)
	}

	return nil
}

func change(before *int32, exists bool, after int32) string {
	wasStopped := before != nil && *before == 0

	switch {
	case after == 0 && (!exists || !wasStopped):
		return "disabled"
	case !exists:
		return "created"
	case wasStopped && after != 0:
		return "enabled"
	default:
		return "updated"
	}
}

func (o Orchestrator) prune(ctx context.Context, desired []equipment.Equipment, current map[string]appsv1.Deployment) error {
	wanted := make(map[string]bool, len(desired))
	for _, e := range desired {
		wanted[deploymentPrefix+e.ID] = true
	}

	propagation := metav1.DeletePropagationBackground
	for name := range current {
		if wanted[name] {
			continue
		}

		err := o.Client.AppsV1().Deployments(namespace).Delete(ctx, name,
			metav1.DeleteOptions{PropagationPolicy: &propagation})
		if apierrors.IsNotFound(err) {
			continue
		}
		if err != nil {
			return fmt.Errorf("delete %s: %w", name, err)
		}
		o.Log.Info("worker removed", "event", "removed", "equipment_id", strings.TrimPrefix(name, deploymentPrefix))
	}

	return nil
}

func replicas(e equipment.Equipment) int32 {
	if e.Enabled {
		return 1
	}

	return 0
}

func render(template string, e equipment.Equipment) string {
	return strings.NewReplacer(
		"${EQUIPMENT}", e.ID,
		"${INTERVAL}", e.Interval,
		"${REPLICAS}", fmt.Sprint(replicas(e)),
	).Replace(template)
}
