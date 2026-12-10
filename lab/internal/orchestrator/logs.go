package orchestrator

import (
	"crypto/subtle"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"worker/internal/equipment"

	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes"
)

const (
	defaultTail     = 200
	maxTail         = 1000
	workerContainer = "worker"
)

type LogServer struct {
	Client kubernetes.Interface
	Token  string
	Log    *slog.Logger
}

func (s LogServer) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.Handle("GET /logs/{id}", s.authorized(s.stream))

	return mux
}

func (s LogServer) stream(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if err := equipment.ValidateID(id); err != nil {
		reply(w, http.StatusBadRequest, err.Error())
		return
	}

	tail := min(max(atoi(r.URL.Query().Get("tail"), defaultTail), 1), maxTail)
	previous := r.URL.Query().Get("previous") == "true"

	pod, err := s.pod(r, id)
	if err != nil {
		s.Log.Error("list pods failed", "event", "failed", "equipment_id", id, "error", err.Error())
		reply(w, http.StatusBadGateway, "could not list pods")
		return
	}
	if pod == "" {
		reply(w, http.StatusNotFound, "no pod for this equipment")
		return
	}

	lines := int64(tail)
	body, err := s.Client.CoreV1().Pods(namespace).GetLogs(pod, &corev1.PodLogOptions{
		Container: workerContainer,
		Follow:    !previous,
		Previous:  previous,
		TailLines: &lines,
	}).Stream(r.Context())
	switch {
	case apierrors.IsBadRequest(err) && previous:
		reply(w, http.StatusGone, "no previous run")
		return
	case apierrors.IsBadRequest(err):
		reply(w, http.StatusConflict, "pod is starting")
		return
	case err != nil:
		s.Log.Error("read logs failed", "event", "failed", "equipment_id", id, "error", err.Error())
		reply(w, http.StatusBadGateway, "could not read logs")
		return
	}
	defer body.Close()

	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.WriteHeader(http.StatusOK)

	_, _ = io.Copy(flushWriter{w: w, flush: http.NewResponseController(w).Flush}, body)
}

func (s LogServer) pod(r *http.Request, id string) (string, error) {
	list, err := s.Client.CoreV1().Pods(namespace).List(r.Context(), metav1.ListOptions{
		LabelSelector: selector + ",equipment=" + id,
	})
	if err != nil {
		return "", err
	}

	live := slices.DeleteFunc(list.Items, func(p corev1.Pod) bool { return p.DeletionTimestamp != nil })
	if len(live) == 0 {
		return "", nil
	}

	newest := slices.MaxFunc(live, func(a, b corev1.Pod) int {
		return a.CreationTimestamp.Time.Compare(b.CreationTimestamp.Time)
	})

	return newest.Name, nil
}

func (s LogServer) authorized(next http.HandlerFunc) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		token, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
		if !ok || subtle.ConstantTimeCompare([]byte(token), []byte(s.Token)) != 1 {
			reply(w, http.StatusUnauthorized, "unauthorized")
			return
		}

		next(w, r)
	})
}

type flushWriter struct {
	w     io.Writer
	flush func() error
}

func (f flushWriter) Write(p []byte) (int, error) {
	n, err := f.w.Write(p)
	if err != nil {
		return n, err
	}

	return n, f.flush()
}

func atoi(value string, fallback int) int {
	n, err := strconv.Atoi(value)
	if err != nil {
		return fallback
	}

	return n
}

func reply(w http.ResponseWriter, status int, message string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]string{"error": message})
}
