package api

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"time"
	"worker/internal/equipment"
)

const maxBody = 1 << 20

type Store interface {
	List(ctx context.Context) ([]equipment.Equipment, error)
	Get(ctx context.Context, id string) (equipment.Equipment, error)
	Create(ctx context.Context, e equipment.Equipment) (equipment.Equipment, error)
	Delete(ctx context.Context, id string) error
	SetEnabled(ctx context.Context, id string, enabled bool) (equipment.Equipment, error)
	SetAllEnabled(ctx context.Context, enabled bool) error
	Update(ctx context.Context, id string, change equipment.Change) (equipment.Equipment, error)
	Report(ctx context.Context, reports []equipment.Report) error
	Ping(ctx context.Context) error
}

type server struct {
	store   Store
	source  LogSource
	token   string
	log     *slog.Logger
	streams chan struct{}
}

func New(store Store, source LogSource, token string, log *slog.Logger) http.Handler {
	s := &server{store: store, source: source, token: token, log: log, streams: make(chan struct{}, maxStreams)}

	mux := http.NewServeMux()
	page := web()
	for _, pattern := range []string{"GET /{$}", "GET /app.js", "GET /style.css"} {
		mux.Handle(pattern, page)
	}
	mux.HandleFunc("GET /equipments", s.list)
	mux.HandleFunc("POST /equipments", s.create)
	mux.HandleFunc("GET /equipments/{id}", s.get)
	mux.HandleFunc("GET /equipments/{id}/logs", s.logs)
	mux.HandleFunc("PATCH /equipments/{id}", s.update)
	mux.HandleFunc("DELETE /equipments/{id}", s.delete)
	mux.HandleFunc("POST /equipments/{id}/start", s.setEnabled(true))
	mux.HandleFunc("POST /equipments/{id}/stop", s.setEnabled(false))
	mux.HandleFunc("POST /equipments/start", s.setAllEnabled(true))
	mux.HandleFunc("POST /equipments/stop", s.setAllEnabled(false))
	mux.Handle("GET /internal/desired", s.authorized(s.desired))
	mux.Handle("PUT /internal/status", s.authorized(s.report))
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) })
	mux.HandleFunc("GET /readyz", s.ready)

	return s.logged(http.NewCrossOriginProtection().Handler(mux))
}

func (s *server) list(w http.ResponseWriter, r *http.Request) {
	list, err := s.store.List(r.Context())
	if err != nil {
		s.fail(w, err)
		return
	}

	current := make([]equipment.Equipment, len(list))
	for i, e := range list {
		current[i] = e.Current()
	}

	reply(w, http.StatusOK, current)
}

func (s *server) get(w http.ResponseWriter, r *http.Request) {
	e, err := s.store.Get(r.Context(), r.PathValue("id"))
	s.respond(w, http.StatusOK, e, err)
}

func (s *server) create(w http.ResponseWriter, r *http.Request) {
	var input struct {
		ID       string `json:"id"`
		Interval string `json:"interval"`
	}
	if err := decode(w, r, &input); err != nil {
		s.fail(w, err)
		return
	}

	e := equipment.Equipment{ID: input.ID, Interval: input.Interval}
	if e.Interval == "" {
		e.Interval = equipment.DefaultInterval
	}
	if err := e.Validate(); err != nil {
		s.fail(w, err)
		return
	}

	created, err := s.store.Create(r.Context(), e)
	s.respond(w, http.StatusCreated, created, err)
}

func (s *server) update(w http.ResponseWriter, r *http.Request) {
	var change equipment.Change
	if err := decode(w, r, &change); err != nil {
		s.fail(w, err)
		return
	}
	if err := change.Validate(); err != nil {
		s.fail(w, err)
		return
	}

	e, err := s.store.Update(r.Context(), r.PathValue("id"), change)
	s.respond(w, http.StatusAccepted, e, err)
}

func (s *server) delete(w http.ResponseWriter, r *http.Request) {
	if err := s.store.Delete(r.Context(), r.PathValue("id")); err != nil {
		s.fail(w, err)
		return
	}

	w.WriteHeader(http.StatusNoContent)
}

func (s *server) setEnabled(enabled bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		e, err := s.store.SetEnabled(r.Context(), r.PathValue("id"), enabled)
		s.respond(w, http.StatusAccepted, e, err)
	}
}

func (s *server) setAllEnabled(enabled bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if err := s.store.SetAllEnabled(r.Context(), enabled); err != nil {
			s.fail(w, err)
			return
		}

		w.WriteHeader(http.StatusAccepted)
	}
}

func (s *server) desired(w http.ResponseWriter, r *http.Request) {
	list, err := s.store.List(r.Context())
	if err != nil {
		s.fail(w, err)
		return
	}
	if list == nil {
		list = []equipment.Equipment{}
	}

	reply(w, http.StatusOK, list)
}

func (s *server) report(w http.ResponseWriter, r *http.Request) {
	var reports []equipment.Report
	if err := decode(w, r, &reports); err != nil {
		s.fail(w, err)
		return
	}
	if err := s.store.Report(r.Context(), reports); err != nil {
		s.fail(w, err)
		return
	}

	w.WriteHeader(http.StatusNoContent)
}

func (s *server) ready(w http.ResponseWriter, r *http.Request) {
	if err := s.store.Ping(r.Context()); err != nil {
		s.fail(w, err)
		return
	}

	w.WriteHeader(http.StatusOK)
}

func (s *server) authorized(next http.HandlerFunc) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		token, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
		if !ok || subtle.ConstantTimeCompare([]byte(token), []byte(s.token)) != 1 {
			reply(w, http.StatusUnauthorized, errorBody{"unauthorized"})
			return
		}

		next(w, r)
	})
}

func (s *server) logged(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		recorder := &statusRecorder{ResponseWriter: w, status: http.StatusOK}

		next.ServeHTTP(recorder, r)

		level := slog.LevelInfo
		routine := r.Method == http.MethodGet || strings.HasPrefix(r.URL.Path, "/internal/")
		if routine && recorder.status < http.StatusBadRequest {
			level = slog.LevelDebug
		}

		s.log.Log(r.Context(), level, "request handled",
			"event", "request",
			"method", r.Method,
			"path", r.URL.Path,
			"status", recorder.status,
			"duration", time.Since(start).String(),
		)
	})
}

type statusRecorder struct {
	http.ResponseWriter
	status int
}

func (r *statusRecorder) WriteHeader(status int) {
	r.status = status
	r.ResponseWriter.WriteHeader(status)
}

func (r *statusRecorder) Unwrap() http.ResponseWriter { return r.ResponseWriter }

type errorBody struct {
	Error string `json:"error"`
}

func (s *server) respond(w http.ResponseWriter, status int, e equipment.Equipment, err error) {
	if err != nil {
		s.fail(w, err)
		return
	}

	reply(w, status, e.Current())
}

func (s *server) fail(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, equipment.ErrInvalid):
		reply(w, http.StatusBadRequest, errorBody{err.Error()})
	case errors.Is(err, equipment.ErrNotFound):
		reply(w, http.StatusNotFound, errorBody{err.Error()})
	case errors.Is(err, equipment.ErrExists):
		reply(w, http.StatusConflict, errorBody{err.Error()})
	default:
		s.log.Error("request failed", "event", "failed", "error", err.Error())
		reply(w, http.StatusInternalServerError, errorBody{"internal error"})
	}
}

func decode(w http.ResponseWriter, r *http.Request, into any) error {
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxBody))
	decoder.DisallowUnknownFields()

	if err := decoder.Decode(into); err != nil {
		return fmt.Errorf("%w: %v", equipment.ErrInvalid, err)
	}

	return nil
}

func reply(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}
