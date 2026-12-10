package orchestrator

import (
	"context"
	"errors"
	"log/slog"
	"testing"
	"worker/internal/equipment"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes/fake"
)

type fakeSource struct {
	desired []equipment.Equipment
	reports []equipment.Report
	err     error
}

func (f *fakeSource) Desired(context.Context) ([]equipment.Equipment, error) { return f.desired, f.err }

func (f *fakeSource) Report(_ context.Context, reports []equipment.Report) error {
	f.reports = reports
	return nil
}

func TestReconcile(t *testing.T) {
	ctx := t.Context()
	client := fake.NewClientset()
	source := &fakeSource{}
	o := Orchestrator{
		Source:       source,
		TemplateFile: "../../k8s/workers/worker.template.yaml",
		Log:          slog.New(slog.DiscardHandler),
		Client:       client,
	}

	reconcile := func(desired ...equipment.Equipment) map[string]int32 {
		t.Helper()
		source.desired = desired
		if err := o.Reconcile(ctx); err != nil {
			t.Fatal(err)
		}

		list, err := client.AppsV1().Deployments(namespace).List(ctx, metav1.ListOptions{})
		if err != nil {
			t.Fatal(err)
		}
		got := map[string]int32{}
		for _, d := range list.Items {
			got[d.Name] = *d.Spec.Replicas
		}
		return got
	}

	one := equipment.Equipment{ID: "psa-01", Interval: "5s"}
	if got := reconcile(one); len(got) != 1 || got["worker-psa-01"] != 0 {
		t.Fatalf("create disabled: %v", got)
	}

	one.Enabled, one.Revision = true, 1
	if got := reconcile(one); got["worker-psa-01"] != 1 {
		t.Fatalf("enable: %v", got)
	}
	if r := source.reports[0]; r.Status != equipment.StatusStarting || r.Revision != 1 {
		t.Fatalf("report: %+v", r)
	}

	client.ClearActions()
	reconcile(one)
	for _, a := range client.Actions() {
		if a.GetVerb() == "patch" {
			t.Fatal("unchanged equipment must not be applied again")
		}
	}

	source.err = errors.New("api down")
	if err := o.Reconcile(ctx); err == nil {
		t.Fatal("expected an error")
	}
	source.err = nil
	if got := reconcile(one); len(got) != 1 {
		t.Fatalf("an unavailable API must not remove workers: %v", got)
	}

	if got := reconcile(); len(got) != 0 {
		t.Fatalf("remove: %v", got)
	}
}

func TestDescribe(t *testing.T) {
	pod := func(status corev1.ContainerStatus) []corev1.Pod {
		return []corev1.Pod{{Status: corev1.PodStatus{ContainerStatuses: []corev1.ContainerStatus{status}}}}
	}
	crash := corev1.ContainerStatus{State: corev1.ContainerState{
		Waiting: &corev1.ContainerStateWaiting{Reason: "CrashLoopBackOff"},
	}}

	tests := []struct {
		name     string
		enabled  bool
		replicas int32
		pods     []corev1.Pod
		want     equipment.Status
	}{
		{"stopped", false, 0, nil, equipment.StatusStopped},
		{"stopping", false, 0, pod(corev1.ContainerStatus{Ready: true}), equipment.StatusStopping},
		{"pending", true, 0, nil, equipment.StatusPending},
		{"no pod yet", true, 1, nil, equipment.StatusStarting},
		{"not ready", true, 1, pod(corev1.ContainerStatus{}), equipment.StatusStarting},
		{"ready", true, 1, pod(corev1.ContainerStatus{Ready: true}), equipment.StatusRunning},
		{"crash loop", true, 1, pod(crash), equipment.StatusFailing},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := describe(equipment.Equipment{Enabled: tt.enabled}, tt.replicas, tt.pods)
			if got.Status != tt.want {
				t.Fatalf("got %s, want %s", got.Status, tt.want)
			}
		})
	}
}
