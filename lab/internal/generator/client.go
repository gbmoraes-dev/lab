package generator

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"time"
	"worker/internal/equipment"
)

type Client struct {
	url  string
	http *http.Client
}

func NewClient(baseURL string) *Client {
	return &Client{url: baseURL, http: &http.Client{Timeout: 10 * time.Second}}
}

func (c *Client) List(ctx context.Context) ([]equipment.Equipment, error) {
	response, err := c.send(ctx, http.MethodGet, "/equipments", nil)
	if err != nil {
		return nil, err
	}
	defer response.Body.Close()

	var list []equipment.Equipment
	if err := json.NewDecoder(response.Body).Decode(&list); err != nil {
		return nil, fmt.Errorf("decode: %w", err)
	}

	return list, nil
}

func (c *Client) Apply(ctx context.Context, change Change) error {
	method, path, body := http.MethodPost, "/equipments/"+url.PathEscape(change.ID)+"/"+change.Action, []byte(nil)

	if change.Action == "interval" {
		encoded, err := json.Marshal(map[string]string{"interval": change.Interval})
		if err != nil {
			return fmt.Errorf("encode: %w", err)
		}
		method, path, body = http.MethodPatch, "/equipments/"+url.PathEscape(change.ID), encoded
	}

	response, err := c.send(ctx, method, path, body)
	if err != nil {
		return err
	}

	return response.Body.Close()
}

func (c *Client) send(ctx context.Context, method, path string, body []byte) (*http.Response, error) {
	request, err := http.NewRequestWithContext(ctx, method, c.url+path, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}

	response, err := c.http.Do(request)
	if err != nil {
		return nil, fmt.Errorf("api: %w", err)
	}
	if response.StatusCode >= http.StatusMultipleChoices {
		response.Body.Close()
		return nil, fmt.Errorf("api: %s %s: %s", method, path, response.Status)
	}

	return response, nil
}
