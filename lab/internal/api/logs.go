package api

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"time"
)

const (
	defaultTail = 200
	maxTail     = 1000
	maxStreams  = 20
	maxLine     = 1 << 20
)

var (
	ErrNoPod      = errors.New("no pod for this equipment")
	ErrStarting   = errors.New("pod is starting")
	ErrNoPrevious = errors.New("no previous run")
)

type LogOptions struct {
	Tail     int
	Previous bool
}

type LogSource interface {
	Stream(ctx context.Context, id string, options LogOptions) (io.ReadCloser, error)
}

type OrchestratorLogs struct {
	url    string
	token  string
	client *http.Client
}

func NewOrchestratorLogs(url, token string) *OrchestratorLogs {
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.ResponseHeaderTimeout = 10 * time.Second

	return &OrchestratorLogs{url: url, token: token, client: &http.Client{Transport: transport}}
}

func (o *OrchestratorLogs) Stream(ctx context.Context, id string, options LogOptions) (io.ReadCloser, error) {
	query := url.Values{
		"tail":     {strconv.Itoa(options.Tail)},
		"previous": {strconv.FormatBool(options.Previous)},
	}

	request, err := http.NewRequestWithContext(ctx, http.MethodGet, o.url+"/logs/"+url.PathEscape(id)+"?"+query.Encode(), nil)
	if err != nil {
		return nil, err
	}
	request.Header.Set("Authorization", "Bearer "+o.token)

	response, err := o.client.Do(request)
	if err != nil {
		return nil, fmt.Errorf("orchestrator: %w", err)
	}

	switch response.StatusCode {
	case http.StatusOK:
		return response.Body, nil
	case http.StatusNotFound:
		response.Body.Close()
		return nil, ErrNoPod
	case http.StatusConflict:
		response.Body.Close()
		return nil, ErrStarting
	case http.StatusGone:
		response.Body.Close()
		return nil, ErrNoPrevious
	default:
		response.Body.Close()
		return nil, fmt.Errorf("orchestrator: %s", response.Status)
	}
}

func (s *server) logs(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if _, err := s.store.Get(r.Context(), id); err != nil {
		s.fail(w, err)
		return
	}

	select {
	case s.streams <- struct{}{}:
		defer func() { <-s.streams }()
	default:
		reply(w, http.StatusTooManyRequests, errorBody{"too many log streams open"})
		return
	}

	options := LogOptions{
		Tail:     min(max(atoi(r.URL.Query().Get("tail"), defaultTail), 1), maxTail),
		Previous: r.URL.Query().Get("previous") == "true",
	}

	controller := http.NewResponseController(w)
	_ = controller.SetWriteDeadline(time.Time{})

	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("X-Accel-Buffering", "no")
	w.WriteHeader(http.StatusOK)
	if _, err := io.WriteString(w, "retry: 3000\n\n"); err != nil || controller.Flush() != nil {
		return
	}

	stream, err := s.source.Stream(r.Context(), id, options)
	switch {
	case errors.Is(err, ErrNoPod):
		send(w, controller, "info", "Sem pod no momento: o worker está desligado ou ainda não foi criado.")
		return
	case errors.Is(err, ErrNoPrevious):
		send(w, controller, "end", "Este pod ainda não teve execução anterior.")
		return
	case errors.Is(err, ErrStarting):
		send(w, controller, "info", "O pod está subindo. Tentando de novo...")
		return
	case err != nil:
		s.log.Error("read logs failed", "event", "failed", "equipment_id", id, "error", err.Error())
		send(w, controller, "info", "Não foi possível ler os logs. Tentando de novo...")
		return
	}
	defer stream.Close()

	scanner := bufio.NewScanner(stream)
	scanner.Buffer(make([]byte, 0, 64*1024), maxLine)
	for scanner.Scan() {
		if send(w, controller, "", scanner.Text()) != nil {
			return
		}
	}

	if options.Previous {
		_ = send(w, controller, "end", "")
	}
}

func send(w io.Writer, controller *http.ResponseController, event, data string) error {
	if event != "" {
		if _, err := fmt.Fprintf(w, "event: %s\n", event); err != nil {
			return err
		}
	}
	if _, err := fmt.Fprintf(w, "data: %s\n\n", data); err != nil {
		return err
	}

	return controller.Flush()
}

func atoi(value string, fallback int) int {
	n, err := strconv.Atoi(value)
	if err != nil {
		return fallback
	}

	return n
}
