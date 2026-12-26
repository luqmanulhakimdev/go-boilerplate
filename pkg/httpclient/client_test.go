package httpclient

import (
	"context"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"go-template/pkg/header"
)

func TestClientRetryAndHeaderPropagation(t *testing.T) {
	var attempts atomic.Int32
	var receivedCID string
	var receivedAPIKey string

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		receivedCID = r.Header.Get(header.CorrelationID)
		receivedAPIKey = r.Header.Get(header.APIKey)

		if attempts.Add(1) == 1 {
			w.WriteHeader(http.StatusServiceUnavailable)
			_, _ = w.Write([]byte(`{"error":"temporary"}`))
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"ok":true,"value":42}`))
	}))
	defer srv.Close()

	client := New(Config{
		BaseURL:        srv.URL,
		Timeout:        2 * time.Second,
		MaxRetries:     2,
		RetryBaseDelay: 10 * time.Millisecond,
		DefaultHeaders: map[string]string{header.APIKey: "secret-key"},
	})

	ctx := header.WithCorrelationID(context.Background(), "cid-test-123")
	var out struct {
		OK    bool `json:"ok"`
		Value int  `json:"value"`
	}

	status, err := client.DoJSON(ctx, http.MethodGet, "/test", nil, nil, &out)
	require.NoError(t, err)
	assert.Equal(t, http.StatusOK, status)
	assert.True(t, out.OK)
	assert.Equal(t, 42, out.Value)
	assert.Equal(t, int32(2), attempts.Load())
	assert.Equal(t, "cid-test-123", receivedCID)
	assert.Equal(t, "secret-key", receivedAPIKey)
}

func TestClientDoesNotRetryOn4xx(t *testing.T) {
	var attempts atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		attempts.Add(1)
		w.WriteHeader(http.StatusBadRequest)
		_, _ = w.Write([]byte(`{"error":"bad request"}`))
	}))
	defer srv.Close()

	client := New(Config{
		BaseURL:        srv.URL,
		MaxRetries:     3,
		RetryBaseDelay: 5 * time.Millisecond,
	})

	status, err := client.DoJSON(context.Background(), http.MethodGet, "/bad", nil, nil, nil)
	assert.Error(t, err)
	assert.Equal(t, http.StatusBadRequest, status)
	assert.Equal(t, int32(1), attempts.Load())
}
