package orchestrator

import (
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes/fake"
)

func workerPod(name, equipment string, deleting bool) *corev1.Pod {
	pod := &corev1.Pod{ObjectMeta: metav1.ObjectMeta{
		Name:      name,
		Namespace: namespace,
		Labels:    map[string]string{"app": "test-worker", "equipment": equipment},
	}}
	if deleting {
		now := metav1.NewTime(time.Now())
		pod.DeletionTimestamp = &now
	}

	return pod
}

func TestLogServer(t *testing.T) {
	client := fake.NewClientset(
		workerPod("worker-psa-01-abc", "psa-01", false),
		workerPod("worker-psa-02-old", "psa-02", true),
	)
	handler := LogServer{Client: client, Token: "secret-token", Log: slog.New(slog.DiscardHandler)}.Handler()

	tests := []struct {
		name, path, token string
		want              int
		contains          string
	}{
		{"streams the pod log", "/logs/psa-01", "secret-token", 200, "fake logs"},
		{"previous run", "/logs/psa-01?previous=true", "secret-token", 200, "fake logs"},
		{"no pod", "/logs/psa-03", "secret-token", 404, "no pod"},
		{"only a terminating pod", "/logs/psa-02", "secret-token", 404, "no pod"},
		{"invalid id", "/logs/PSA%2001", "secret-token", 400, "lowercase"},
		{"label selector injection", "/logs/psa-01,app=x", "secret-token", 400, "lowercase"},
		{"missing token", "/logs/psa-01", "", 401, "unauthorized"},
		{"wrong token", "/logs/psa-01", "nope", 401, "unauthorized"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			request := httptest.NewRequest(http.MethodGet, tt.path, nil)
			if tt.token != "" {
				request.Header.Set("Authorization", "Bearer "+tt.token)
			}
			response := httptest.NewRecorder()

			handler.ServeHTTP(response, request)

			if response.Code != tt.want || !strings.Contains(response.Body.String(), tt.contains) {
				t.Fatalf("got %d %q, want %d containing %q", response.Code, response.Body, tt.want, tt.contains)
			}
		})
	}
}
