package api

import (
	"context"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"worker/internal/equipment"
)

type memoryStore struct {
	Store
	items []equipment.Equipment
}

func (m *memoryStore) find(id string) int {
	return slices.IndexFunc(m.items, func(e equipment.Equipment) bool { return e.ID == id })
}

func (m *memoryStore) Get(_ context.Context, id string) (equipment.Equipment, error) {
	i := m.find(id)
	if i < 0 {
		return equipment.Equipment{}, equipment.ErrNotFound
	}

	return m.items[i], nil
}

func (m *memoryStore) List(context.Context) ([]equipment.Equipment, error) { return m.items, nil }

func (m *memoryStore) Create(_ context.Context, e equipment.Equipment) (equipment.Equipment, error) {
	if m.find(e.ID) >= 0 {
		return equipment.Equipment{}, equipment.ErrExists
	}
	e.Status = equipment.StatusStopped
	m.items = append(m.items, e)

	return e, nil
}

func (m *memoryStore) SetEnabled(_ context.Context, id string, enabled bool) (equipment.Equipment, error) {
	i := m.find(id)
	if i < 0 {
		return equipment.Equipment{}, equipment.ErrNotFound
	}
	m.items[i].Enabled = enabled
	m.items[i].Revision++

	return m.items[i], nil
}

func (m *memoryStore) Update(_ context.Context, id string, change equipment.Change) (equipment.Equipment, error) {
	i := m.find(id)
	if i < 0 {
		return equipment.Equipment{}, equipment.ErrNotFound
	}
	if change.ID != "" && change.ID != id && m.find(change.ID) >= 0 {
		return equipment.Equipment{}, equipment.ErrExists
	}
	if change.ID != "" {
		m.items[i].ID = change.ID
	}
	if change.Interval != "" {
		m.items[i].Interval = change.Interval
	}
	m.items[i].Revision++

	return m.items[i], nil
}

func TestRoutes(t *testing.T) {
	handler := New(&memoryStore{}, nil, "secret-token", slog.New(slog.DiscardHandler))

	tests := []struct {
		name, method, path, body, token string
		want                            int
		contains                        string
	}{
		{name: "page", method: "GET", path: "/", want: 200, contains: "<title>"},
		{name: "script", method: "GET", path: "/app.js", want: 200, contains: "refresh"},
		{name: "empty list", method: "GET", path: "/equipments", want: 200, contains: "[]"},
		{name: "register", method: "POST", path: "/equipments", body: `{"id":"psa-01"}`, want: 201, contains: `"interval":"5s"`},
		{name: "duplicate", method: "POST", path: "/equipments", body: `{"id":"psa-01"}`, want: 409},
		{name: "invalid id", method: "POST", path: "/equipments", body: `{"id":"PSA 1"}`, want: 400},
		{name: "unknown field", method: "POST", path: "/equipments", body: `{"id":"a","enabled":true}`, want: 400},
		{name: "second equipment", method: "POST", path: "/equipments", body: `{"id":"psa-02"}`, want: 201},
		{name: "update interval", method: "PATCH", path: "/equipments/psa-01", body: `{"interval":"10s"}`, want: 202, contains: `"interval":"10s"`},
		{name: "update id", method: "PATCH", path: "/equipments/psa-01", body: `{"id":"psa-10"}`, want: 202, contains: `"id":"psa-10"`},
		{name: "update both", method: "PATCH", path: "/equipments/psa-10", body: `{"id":"psa-01","interval":"3s"}`, want: 202, contains: `"interval":"3s"`},
		{name: "update to existing id", method: "PATCH", path: "/equipments/psa-01", body: `{"id":"psa-02"}`, want: 409},
		{name: "update nothing", method: "PATCH", path: "/equipments/psa-01", body: `{}`, want: 400},
		{name: "update invalid id", method: "PATCH", path: "/equipments/psa-01", body: `{"id":"PSA 1"}`, want: 400},
		{name: "update invalid interval", method: "PATCH", path: "/equipments/psa-01", body: `{"interval":"1ms"}`, want: 400},
		{name: "update unknown", method: "PATCH", path: "/equipments/psa-99", body: `{"interval":"5s"}`, want: 404},
		{name: "start", method: "POST", path: "/equipments/psa-01/start", want: 202, contains: `"status":"pending"`},
		{name: "start unknown", method: "POST", path: "/equipments/psa-99/start", want: 404},
		{name: "start with get", method: "GET", path: "/equipments/psa-01/start", want: 405},
		{name: "internal without token", method: "GET", path: "/internal/desired", want: 401},
		{name: "internal wrong token", method: "GET", path: "/internal/desired", token: "nope", want: 401},
		{name: "internal", method: "GET", path: "/internal/desired", token: "secret-token", want: 200, contains: "psa-01"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			request := httptest.NewRequest(tt.method, tt.path, strings.NewReader(tt.body))
			if tt.token != "" {
				request.Header.Set("Authorization", "Bearer "+tt.token)
			}
			response := httptest.NewRecorder()

			handler.ServeHTTP(response, request)

			if response.Code != tt.want {
				t.Fatalf("status %d, want %d: %s", response.Code, tt.want, response.Body)
			}
			if !strings.Contains(response.Body.String(), tt.contains) {
				t.Fatalf("body %s does not contain %s", response.Body, tt.contains)
			}
		})
	}
}

func TestRejectsCrossOriginWrites(t *testing.T) {
	handler := New(&memoryStore{}, nil, "secret-token", slog.New(slog.DiscardHandler))
	request := httptest.NewRequest(http.MethodPost, "/equipments/start", nil)
	request.Header.Set("Sec-Fetch-Site", "cross-site")
	response := httptest.NewRecorder()

	handler.ServeHTTP(response, request)

	if response.Code != http.StatusForbidden {
		t.Fatalf("status %d, want 403", response.Code)
	}
}
