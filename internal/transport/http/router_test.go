package http_test

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/redis/go-redis/v9"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"go-template/internal/config"
	"go-template/internal/domain"
	"go-template/internal/infrastructure/cache"
	"go-template/internal/infrastructure/messaging"
	"go-template/internal/integration/externalapi"
	"go-template/internal/service"
	httptransport "go-template/internal/transport/http"
	"go-template/internal/transport/http/handler"
	"go-template/pkg/apperror"
	"go-template/pkg/header"
	"go-template/pkg/jwt"
	"go-template/pkg/metrics"
)

type fakeUserRepo struct {
	users map[string]*domain.User
}

func (f *fakeUserRepo) Create(_ context.Context, u *domain.User) error {
	cp := *u
	f.users[u.ID] = &cp
	return nil
}
func (f *fakeUserRepo) GetByID(_ context.Context, id string) (*domain.User, error) {
	u, ok := f.users[id]
	if !ok {
		return nil, apperror.NotFound("user not found")
	}
	cp := *u
	return &cp, nil
}
func (f *fakeUserRepo) GetByEmail(_ context.Context, email string) (*domain.User, error) {
	for _, u := range f.users {
		if u.Email == email {
			cp := *u
			return &cp, nil
		}
	}
	return nil, apperror.NotFound("user not found")
}
func (f *fakeUserRepo) List(_ context.Context, _, _ int) ([]domain.User, int64, error) {
	res := make([]domain.User, 0, len(f.users))
	for _, u := range f.users {
		res = append(res, *u)
	}
	return res, int64(len(res)), nil
}

type fakeItemRepo struct {
	items map[string]*domain.Item
}

func (f *fakeItemRepo) Create(_ context.Context, it *domain.Item) error {
	cp := *it
	f.items[it.ID] = &cp
	return nil
}
func (f *fakeItemRepo) GetByID(_ context.Context, id string) (*domain.Item, error) {
	it, ok := f.items[id]
	if !ok || it.DeletedAt != nil {
		return nil, apperror.NotFound("item not found")
	}
	cp := *it
	return &cp, nil
}
func (f *fakeItemRepo) GetBySKU(_ context.Context, sku string) (*domain.Item, error) {
	for _, it := range f.items {
		if it.SKU == sku && it.DeletedAt == nil {
			cp := *it
			return &cp, nil
		}
	}
	return nil, apperror.NotFound("item not found")
}
func (f *fakeItemRepo) List(_ context.Context, _ domain.ItemFilter) ([]domain.Item, int64, error) {
	res := make([]domain.Item, 0, len(f.items))
	for _, it := range f.items {
		if it.DeletedAt == nil {
			res = append(res, *it)
		}
	}
	return res, int64(len(res)), nil
}
func (f *fakeItemRepo) Update(_ context.Context, it *domain.Item) error {
	cp := *it
	f.items[it.ID] = &cp
	return nil
}
func (f *fakeItemRepo) SoftDelete(_ context.Context, id string) error {
	it, ok := f.items[id]
	if !ok {
		return apperror.NotFound("item not found")
	}
	now := time.Now().UTC()
	it.DeletedAt = &now
	return nil
}

type fakeExtClient struct{}

func (f *fakeExtClient) GetPost(_ context.Context, id int) (*externalapi.ExternalPost, error) {
	return &externalapi.ExternalPost{ID: id, Title: "Mock Post", Body: "Mock Body"}, nil
}

func TestRouter_EndToEndFlow(t *testing.T) {
	mr, err := miniredis.Run()
	require.NoError(t, err)
	defer mr.Close()

	rdb := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	cacheStore := cache.NewRedisFromClient(rdb, time.Minute)
	defer func() { _ = cacheStore.Close() }()

	cfg := &config.Config{
		App:         config.AppConfig{Name: "go-template", Env: "test", Version: "1.0.0"},
		Idempotency: config.IdempotencyConfig{Enabled: true, TTL: time.Minute},
		RateLimit:   config.RateLimitConfig{Enabled: false},
	}

	jwtMgr := jwt.NewManager("test-secret", "go-template", time.Minute, time.Hour)
	appMetrics := metrics.New(prometheus.NewRegistry(), "test_e2e")

	userRepo := &fakeUserRepo{users: make(map[string]*domain.User)}
	itemRepo := &fakeItemRepo{items: make(map[string]*domain.Item)}

	authSvc := service.NewAuthService(userRepo, jwtMgr)
	itemSvc := service.NewItemService(itemRepo, cacheStore, messaging.NewNoopPublisher(), &fakeExtClient{}, "items.events", time.Minute)

	router := httptransport.NewRouter(httptransport.RouterDeps{
		Config:        cfg,
		JWTManager:    jwtMgr,
		CacheStore:    cacheStore,
		Metrics:       appMetrics,
		HealthHandler: handler.NewHealthHandler("go-template", "1.0.0", nil, cacheStore),
		AuthHandler:   handler.NewAuthHandler(authSvc),
		ItemHandler:   handler.NewItemHandler(itemSvc),
	})

	// 1. Health check
	w := httptest.NewRecorder()
	router.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/health", nil))
	assert.Equal(t, http.StatusOK, w.Code)
	assert.NotEmpty(t, w.Header().Get(header.CorrelationID))

	// 2. Register user
	regBody := []byte(`{"name":"Bob","email":"bob@example.com","password":"password123"}`)
	w = httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/register", bytes.NewReader(regBody))
	req.Header.Set("Content-Type", "application/json")
	router.ServeHTTP(w, req)
	require.Equal(t, http.StatusCreated, w.Code)

	var regResp struct {
		Data struct {
			Tokens struct {
				AccessToken string `json:"access_token"`
			} `json:"tokens"`
		} `json:"data"`
	}
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &regResp))
	token := regResp.Data.Tokens.AccessToken
	require.NotEmpty(t, token)

	// 3. Create item with Idempotency-Key
	itemBody := []byte(`{"sku":"ITEM-1","name":"Laptop","price":15000000,"stock":5}`)
	w = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPost, "/api/v1/items", bytes.NewReader(itemBody))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set(header.Authorization, "Bearer "+token)
	req.Header.Set(header.IdempotencyKey, "create-laptop-1")
	router.ServeHTTP(w, req)
	require.Equal(t, http.StatusCreated, w.Code)
	firstRespBody := w.Body.String()

	// 4. Replay same Idempotency-Key -> returns cached response
	w = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPost, "/api/v1/items", bytes.NewReader(itemBody))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set(header.Authorization, "Bearer "+token)
	req.Header.Set(header.IdempotencyKey, "create-laptop-1")
	router.ServeHTTP(w, req)
	assert.Equal(t, http.StatusCreated, w.Code)
	assert.Equal(t, "true", w.Header().Get(header.IdempotentReply))
	assert.Equal(t, firstRespBody, w.Body.String())

	// 5. Regular user hitting admin route -> 403 Forbidden
	w = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodGet, "/api/v1/admin/users", nil)
	req.Header.Set(header.Authorization, "Bearer "+token)
	router.ServeHTTP(w, req)
	assert.Equal(t, http.StatusForbidden, w.Code)

	// 6. External API integration endpoint
	w = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodGet, "/api/v1/integrations/posts/1", nil)
	req.Header.Set(header.Authorization, "Bearer "+token)
	router.ServeHTTP(w, req)
	assert.Equal(t, http.StatusOK, w.Code)
	assert.Contains(t, w.Body.String(), "Mock Post")
}
