package externalapi

import (
	"context"
	"fmt"
	"net/http"

	"go-template/internal/config"
	"go-template/pkg/header"
	"go-template/pkg/httpclient"
)

// ExternalPost represents an example payload from an upstream REST API.
type ExternalPost struct {
	UserID int    `json:"userId"`
	ID     int    `json:"id"`
	Title  string `json:"title"`
	Body   string `json:"body"`
}

// Client defines the contract for external API integration.
type Client interface {
	GetPost(ctx context.Context, id int) (*ExternalPost, error)
}

type client struct {
	http *httpclient.Client
}

// NewClient initializes a resilient external API client with correlation ID propagation and retries.
func NewClient(cfg config.ExternalAPIConfig) Client {
	defaultHeaders := map[string]string{}
	if cfg.APIKey != "" {
		defaultHeaders[header.APIKey] = cfg.APIKey
	}
	return &client{
		http: httpclient.New(httpclient.Config{
			BaseURL:        cfg.BaseURL,
			Timeout:        cfg.Timeout,
			MaxRetries:     cfg.MaxRetries,
			RetryBaseDelay: cfg.RetryBaseDelay,
			DefaultHeaders: defaultHeaders,
		}),
	}
}

// GetPost fetches a post by ID from the configured upstream API.
func (c *client) GetPost(ctx context.Context, id int) (*ExternalPost, error) {
	var post ExternalPost
	path := fmt.Sprintf("/posts/%d", id)
	_, err := c.http.DoJSON(ctx, http.MethodGet, path, nil, nil, &post)
	if err != nil {
		return nil, fmt.Errorf("external api get post %d: %w", id, err)
	}
	return &post, nil
}
