package httpclient

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"time"

	"go-template/pkg/header"
)

// Config configures the outbound HTTP client.
type Config struct {
	BaseURL        string
	Timeout        time.Duration
	MaxRetries     int
	RetryBaseDelay time.Duration
	DefaultHeaders map[string]string
}

// Client is a resilient outbound HTTP client with retry and header propagation.
type Client struct {
	httpClient     *http.Client
	baseURL        string
	maxRetries     int
	retryBaseDelay time.Duration
	defaultHeaders map[string]string
}

// New creates a new outbound HTTP Client.
func New(cfg Config) *Client {
	if cfg.Timeout <= 0 {
		cfg.Timeout = 10 * time.Second
	}
	if cfg.RetryBaseDelay <= 0 {
		cfg.RetryBaseDelay = 200 * time.Millisecond
	}
	return &Client{
		httpClient: &http.Client{
			Timeout: cfg.Timeout,
		},
		baseURL:        cfg.BaseURL,
		maxRetries:     cfg.MaxRetries,
		retryBaseDelay: cfg.RetryBaseDelay,
		defaultHeaders: cfg.DefaultHeaders,
	}
}

// DoJSON executes an HTTP request with optional JSON body, retries on transient errors (5xx/network),
// automatically propagates correlation/request IDs from ctx, and decodes JSON into out.
func (c *Client) DoJSON(ctx context.Context, method, path string, reqBody any, extraHeaders map[string]string, out any) (int, error) {
	var bodyBytes []byte
	if reqBody != nil {
		var err error
		bodyBytes, err = json.Marshal(reqBody)
		if err != nil {
			return 0, fmt.Errorf("marshal request body: %w", err)
		}
	}

	url := c.baseURL + path
	var lastErr error
	var lastStatus int

	for attempt := 0; attempt <= c.maxRetries; attempt++ {
		if attempt > 0 {
			backoff := c.retryBaseDelay * time.Duration(1<<(attempt-1))
			select {
			case <-ctx.Done():
				return 0, ctx.Err()
			case <-time.After(backoff):
			}
			slog.WarnContext(ctx, "retrying outbound http request",
				slog.String("method", method),
				slog.String("url", url),
				slog.Int("attempt", attempt),
			)
		}

		var bodyReader io.Reader
		if bodyBytes != nil {
			bodyReader = bytes.NewReader(bodyBytes)
		}

		req, err := http.NewRequestWithContext(ctx, method, url, bodyReader)
		if err != nil {
			return 0, fmt.Errorf("create request: %w", err)
		}

		req.Header.Set(header.Accept, "application/json")
		if bodyBytes != nil {
			req.Header.Set(header.ContentType, "application/json")
		}
		if cid := header.GetCorrelationID(ctx); cid != "" {
			req.Header.Set(header.CorrelationID, cid)
		}
		if rid := header.GetRequestID(ctx); rid != "" {
			req.Header.Set(header.RequestID, rid)
		}
		for k, v := range c.defaultHeaders {
			req.Header.Set(k, v)
		}
		for k, v := range extraHeaders {
			req.Header.Set(k, v)
		}

		resp, err := c.httpClient.Do(req)
		if err != nil {
			lastErr = err
			continue
		}

		respBody, readErr := io.ReadAll(resp.Body)
		_ = resp.Body.Close()
		lastStatus = resp.StatusCode

		if readErr != nil {
			lastErr = readErr
			continue
		}

		if resp.StatusCode >= 500 {
			lastErr = fmt.Errorf("upstream returned status %d: %s", resp.StatusCode, string(respBody))
			continue
		}

		if resp.StatusCode >= 400 {
			return resp.StatusCode, fmt.Errorf("upstream client error %d: %s", resp.StatusCode, string(respBody))
		}

		if out != nil && len(respBody) > 0 {
			if err := json.Unmarshal(respBody, out); err != nil {
				return resp.StatusCode, fmt.Errorf("decode response: %w", err)
			}
		}

		return resp.StatusCode, nil
	}

	return lastStatus, fmt.Errorf("outbound request %s %s failed after %d retries: %w", method, url, c.maxRetries, lastErr)
}
