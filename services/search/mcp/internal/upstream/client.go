// Package upstream talks to the private search stack: SearXNG, Firecrawl and the
// two rerankers. Every network call in this server lives here.
package upstream

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"time"
)

// Client is a JSON HTTP client whose errors never echo response bodies, so
// credentials or page content cannot leak into tool results.
type Client struct {
	http    *http.Client
	timeout time.Duration
}

// NewClient creates a client whose per-request timeout is bounded by timeout
// and by the caller's remaining context budget.
func NewClient(timeout time.Duration) *Client {
	return &Client{http: &http.Client{}, timeout: timeout}
}

// GetJSON fetches target and decodes the JSON body into out.
func (c *Client) GetJSON(ctx context.Context, target string, out any) error {
	return c.Do(ctx, http.MethodGet, target, nil, out, nil)
}

// PostJSON sends body as JSON and decodes the response into out.
func (c *Client) PostJSON(ctx context.Context, target string, body, out any, header map[string]string) error {
	return c.Do(ctx, http.MethodPost, target, body, out, header)
}

// Do performs one bounded JSON request.
func (c *Client) Do(ctx context.Context, method, target string, body, out any, header map[string]string) error {
	parsed, err := url.Parse(target)
	if err != nil {
		return fmt.Errorf("Request to %s failed: %v", target, err)
	}
	endpoint := parsed.Host + parsed.Path

	ctx, cancel := clampTimeout(ctx, c.timeout)
	defer cancel()

	var reader io.Reader
	if body != nil {
		encoded, err := json.Marshal(body)
		if err != nil {
			return fmt.Errorf("Request to %s failed: %v", endpoint, err)
		}
		reader = bytes.NewReader(encoded)
	}
	request, err := http.NewRequestWithContext(ctx, method, target, reader)
	if err != nil {
		return fmt.Errorf("Request to %s failed: %v", endpoint, err)
	}
	if body != nil {
		request.Header.Set("content-type", "application/json")
	}
	for key, value := range header {
		request.Header.Set(key, value)
	}
	response, err := c.http.Do(request)
	if err != nil {
		return fmt.Errorf("Request to %s failed: %v", endpoint, err)
	}
	defer response.Body.Close()
	if response.StatusCode < 200 || response.StatusCode > 299 {
		// Drain a bounded amount so the connection can be reused; the body is
		// never included in the error.
		_, _ = io.Copy(io.Discard, io.LimitReader(response.Body, 4<<10))
		return fmt.Errorf("Request to %s failed: HTTP %d", endpoint, response.StatusCode)
	}
	if out == nil {
		_, _ = io.Copy(io.Discard, response.Body)
		return nil
	}
	if err := json.NewDecoder(response.Body).Decode(out); err != nil {
		return fmt.Errorf("Request to %s failed: invalid JSON: %v", endpoint, err)
	}
	return nil
}

// clampTimeout shortens timeout to whatever remains of the tool deadline.
func clampTimeout(ctx context.Context, timeout time.Duration) (context.Context, context.CancelFunc) {
	if deadline, ok := ctx.Deadline(); ok {
		if remaining := time.Until(deadline); remaining < timeout {
			timeout = remaining
		}
	}
	if timeout <= 0 {
		timeout = time.Millisecond
	}
	return context.WithTimeout(ctx, timeout)
}
