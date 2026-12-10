package orchestrator

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"time"
	"worker/internal/equipment"
)

type APISource struct {
	url    string
	token  string
	client *http.Client
}

func NewAPISource(url, token string) *APISource {
	return &APISource{url: url, token: token, client: &http.Client{Timeout: 10 * time.Second}}
}

func (s *APISource) Desired(ctx context.Context) ([]equipment.Equipment, error) {
	var list []equipment.Equipment
	if err := s.do(ctx, http.MethodGet, "/internal/desired", nil, &list); err != nil {
		return nil, err
	}
	if list == nil {
		return nil, errors.New("api returned no list")
	}

	return list, nil
}

func (s *APISource) Report(ctx context.Context, reports []equipment.Report) error {
	return s.do(ctx, http.MethodPut, "/internal/status", reports, nil)
}

func (s *APISource) do(ctx context.Context, method, path string, body, into any) error {
	var payload io.Reader
	if body != nil {
		encoded, err := json.Marshal(body)
		if err != nil {
			return fmt.Errorf("encode: %w", err)
		}
		payload = bytes.NewReader(encoded)
	}

	request, err := http.NewRequestWithContext(ctx, method, s.url+path, payload)
	if err != nil {
		return err
	}
	request.Header.Set("Authorization", "Bearer "+s.token)

	response, err := s.client.Do(request)
	if err != nil {
		return fmt.Errorf("api: %w", err)
	}
	defer response.Body.Close()

	if response.StatusCode >= http.StatusMultipleChoices {
		return fmt.Errorf("api: %s %s: %s", method, path, response.Status)
	}
	if into == nil {
		return nil
	}
	if err := json.NewDecoder(response.Body).Decode(into); err != nil {
		return fmt.Errorf("api: decode: %w", err)
	}

	return nil
}
