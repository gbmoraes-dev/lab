package orchestrator

import (
	"context"
	"fmt"
	"worker/internal/equipment"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

func (o Orchestrator) observe(ctx context.Context, desired []equipment.Equipment) ([]equipment.Report, error) {
	deployments, err := o.deployments(ctx)
	if err != nil {
		return nil, err
	}

	pods, err := o.Client.CoreV1().Pods(namespace).List(ctx, metav1.ListOptions{LabelSelector: selector})
	if err != nil {
		return nil, fmt.Errorf("list pods: %w", err)
	}

	byEquipment := map[string][]corev1.Pod{}
	for _, p := range pods.Items {
		byEquipment[p.Labels["equipment"]] = append(byEquipment[p.Labels["equipment"]], p)
	}

	reports := make([]equipment.Report, len(desired))
	for i, e := range desired {
		var current int32
		if d, ok := deployments[deploymentPrefix+e.ID]; ok && d.Spec.Replicas != nil {
			current = *d.Spec.Replicas
		}
		reports[i] = describe(e, current, byEquipment[e.ID])
	}

	return reports, nil
}

func describe(e equipment.Equipment, replicas int32, pods []corev1.Pod) equipment.Report {
	report := equipment.Report{ID: e.ID, Revision: e.Revision}

	if !e.Enabled {
		report.Status = equipment.StatusStopped
		if replicas > 0 || len(pods) > 0 {
			report.Status = equipment.StatusStopping
		}
		return report
	}

	if replicas == 0 {
		report.Status = equipment.StatusPending
		return report
	}

	report.Status = equipment.StatusStarting
	for _, p := range pods {
		if p.DeletionTimestamp != nil {
			continue
		}

		for _, c := range p.Status.ContainerStatuses {
			report.Restarts = c.RestartCount

			switch {
			case c.Ready:
				report.Status = equipment.StatusRunning
			case c.State.Terminated != nil:
				report.Status, report.Reason = equipment.StatusFailing, c.State.Terminated.Reason
			case c.State.Waiting != nil && c.State.Waiting.Reason != "ContainerCreating":
				report.Status, report.Reason = equipment.StatusFailing, c.State.Waiting.Reason
			}
		}
	}

	return report
}
