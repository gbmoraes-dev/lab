package worker

import (
	"net/http"
	"sync/atomic"
	"time"
)

const minSilence = 10 * time.Second

type Health struct {
	last    atomic.Int64
	silence time.Duration
}

func NewHealth(interval time.Duration) *Health {
	return &Health{silence: max(3*interval, minSilence)}
}

func (h *Health) Beat() {
	h.last.Store(time.Now().UnixNano())
}

func (h *Health) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /ready", func(w http.ResponseWriter, _ *http.Request) {
		answer(w, h.last.Load() != 0)
	})
	mux.HandleFunc("GET /live", func(w http.ResponseWriter, _ *http.Request) {
		last := h.last.Load()
		answer(w, last == 0 || time.Since(time.Unix(0, last)) < h.silence)
	})

	return mux
}

func answer(w http.ResponseWriter, ok bool) {
	if !ok {
		w.WriteHeader(http.StatusServiceUnavailable)
		return
	}

	w.WriteHeader(http.StatusOK)
}
