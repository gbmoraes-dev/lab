package api

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"worker/internal/equipment"
)

type fakeLogs struct {
	body    string
	err     error
	options LogOptions
}

func (f *fakeLogs) Stream(_ context.Context, _ string, options LogOptions) (io.ReadCloser, error) {
	f.options = options
	if f.err != nil {
		return nil, f.err
	}

	return io.NopCloser(strings.NewReader(f.body)), nil
}

func TestLogs(t *testing.T) {
	tests := []struct {
		name     string
		path     string
		source   fakeLogs
		want     int
		contains []string
		options  LogOptions
	}{
		{
			name: "lines become events", path: "/equipments/psa-01/logs", source: fakeLogs{body: "one\ntwo\n"},
			want: 200, contains: []string{"retry: 3000\n\n", "data: one\n\n", "data: two\n\n"}, options: LogOptions{Tail: 200},
		},
		{
			name: "tail is limited", path: "/equipments/psa-01/logs?tail=999999", source: fakeLogs{body: "x\n"},
			want: 200, contains: []string{"data: x"}, options: LogOptions{Tail: 1000},
		},
		{
			name: "previous run ends the stream", path: "/equipments/psa-01/logs?previous=true", source: fakeLogs{body: "old\n"},
			want: 200, contains: []string{"data: old\n\n", "event: end\n"}, options: LogOptions{Tail: 200, Previous: true},
		},
		{
			name: "no pod", path: "/equipments/psa-01/logs", source: fakeLogs{err: ErrNoPod},
			want: 200, contains: []string{"event: info\ndata: Sem pod"}, options: LogOptions{Tail: 200},
		},
		{
			name: "pod starting", path: "/equipments/psa-01/logs", source: fakeLogs{err: ErrStarting},
			want: 200, contains: []string{"event: info\ndata: O pod está subindo"}, options: LogOptions{Tail: 200},
		},
		{
			name: "no previous run", path: "/equipments/psa-01/logs?previous=true", source: fakeLogs{err: ErrNoPrevious},
			want: 200, contains: []string{"event: end\ndata: Este pod ainda não"}, options: LogOptions{Tail: 200, Previous: true},
		},
		{name: "unknown equipment", path: "/equipments/psa-99/logs", want: 404},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			store := &memoryStore{items: []equipment.Equipment{{ID: "psa-01", Interval: "5s"}}}
			handler := New(store, &tt.source, "secret-token", slog.New(slog.DiscardHandler))
			response := httptest.NewRecorder()

			handler.ServeHTTP(response, httptest.NewRequest(http.MethodGet, tt.path, nil))

			if response.Code != tt.want {
				t.Fatalf("status %d, want %d", response.Code, tt.want)
			}
			for _, part := range tt.contains {
				if !strings.Contains(response.Body.String(), part) {
					t.Fatalf("body %q does not contain %q", response.Body, part)
				}
			}
			if tt.want == 200 && tt.source.options != tt.options {
				t.Fatalf("options %+v, want %+v", tt.source.options, tt.options)
			}
		})
	}
}
