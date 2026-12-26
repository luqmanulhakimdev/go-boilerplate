package service

import (
	"context"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/redis/go-redis/v9"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"go-template/internal/domain"
	"go-template/internal/infrastructure/cache"
	"go-template/internal/integration/externalapi"
	"go-template/pkg/apperror"
	"go-template/pkg/helper"
)

type memItemRepo struct {
	items map[string]*domain.Item
}

func newMemItemRepo() *memItemRepo {
	return &memItemRepo{items: make(map[string]*domain.Item)}
}

func (m *memItemRepo) Create(_ context.Context, item *domain.Item) error {
	cp := *item
	m.items[item.ID] = &cp
	return nil
}

func (m *memItemRepo) GetByID(_ context.Context, id string) (*domain.Item, error) {
	it, ok := m.items[id]
	if !ok || it.DeletedAt != nil {
		return nil, apperror.NotFound("item not found")
	}
	cp := *it
	return &cp, nil
}

func (m *memItemRepo) GetBySKU(_ context.Context, sku string) (*domain.Item, error) {
	for _, it := range m.items {
		if it.SKU == sku && it.DeletedAt == nil {
			cp := *it
			return &cp, nil
		}
	}
	return nil, apperror.NotFound("item not found")
}

func (m *memItemRepo) List(_ context.Context, filter domain.ItemFilter) ([]domain.Item, int64, error) {
	out := make([]domain.Item, 0)
	for _, it := range m.items {
		if it.DeletedAt != nil {
			continue
		}
		if filter.Status != "" && it.Status != filter.Status {
			continue
		}
		out = append(out, *it)
	}
	return out, int64(len(out)), nil
}

func (m *memItemRepo) Update(_ context.Context, item *domain.Item) error {
	if _, ok := m.items[item.ID]; !ok {
		return apperror.NotFound("item not found")
	}
	cp := *item
	m.items[item.ID] = &cp
	return nil
}

func (m *memItemRepo) SoftDelete(_ context.Context, id string) error {
	it, ok := m.items[id]
	if !ok || it.DeletedAt != nil {
		return apperror.NotFound("item not found")
	}
	now := time.Now().UTC()
	it.DeletedAt = &now
	return nil
}

type spyPublisher struct {
	events []string
}

func (s *spyPublisher) Publish(_ context.Context, _, _, eventType string, _ any) error {
	s.events = append(s.events, eventType)
	return nil
}

func (s *spyPublisher) Close() error { return nil }

type stubExtClient struct{}

func (s *stubExtClient) GetPost(_ context.Context, id int) (*externalapi.ExternalPost, error) {
	return &externalapi.ExternalPost{ID: id, Title: "External Title", Body: "Body"}, nil
}

func TestItemService_CRUDWithCacheAndEvents(t *testing.T) {
	mr, err := miniredis.Run()
	require.NoError(t, err)
	defer mr.Close()

	rdb := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	cacheStore := cache.NewRedisFromClient(rdb, time.Minute)
	defer func() { _ = cacheStore.Close() }()

	repo := newMemItemRepo()
	pub := &spyPublisher{}
	svc := NewItemService(repo, cacheStore, pub, &stubExtClient{}, "items.events", time.Minute)
	ctx := context.Background()

	// Create
	created, err := svc.Create(ctx, CreateItemInput{
		SKU:         "sku-100",
		Name:        "Mechanical Keyboard",
		Description: "Tactile switches",
		Price:       250000,
		Stock:       15,
	})
	require.NoError(t, err)
	assert.Equal(t, "SKU-100", created.SKU)
	assert.Equal(t, []string{domain.EventItemCreated}, pub.events)

	// Duplicate SKU fails with Conflict
	_, err = svc.Create(ctx, CreateItemInput{
		SKU:   "SKU-100",
		Name:  "Duplicate",
		Price: 100,
		Stock: 1,
	})
	var appErr *apperror.AppError
	require.ErrorAs(t, err, &appErr)
	assert.Equal(t, apperror.CodeConflict, appErr.Code)

	// GetByID hits Redis cache
	fetched, err := svc.GetByID(ctx, created.ID)
	require.NoError(t, err)
	assert.Equal(t, created.Name, fetched.Name)

	// Update invalidates cache & publishes event
	updated, err := svc.Update(ctx, created.ID, UpdateItemInput{
		Name:  helper.Ptr("Updated Keyboard"),
		Price: helper.Ptr(int64(300000)),
	})
	require.NoError(t, err)
	assert.Equal(t, "Updated Keyboard", updated.Name)
	assert.Equal(t, int64(300000), updated.Price)
	assert.Equal(t, []string{domain.EventItemCreated, domain.EventItemUpdated}, pub.events)

	// List
	items, meta, err := svc.List(ctx, "", "", helper.Pagination{Page: 1, PerPage: 10})
	require.NoError(t, err)
	assert.Len(t, items, 1)
	assert.Equal(t, int64(1), meta.TotalItems)

	// External API integration
	post, err := svc.FetchExternalReference(ctx, 7)
	require.NoError(t, err)
	assert.Equal(t, 7, post.ID)

	// Delete
	require.NoError(t, svc.Delete(ctx, created.ID))
	assert.Equal(t, []string{domain.EventItemCreated, domain.EventItemUpdated, domain.EventItemDeleted}, pub.events)

	_, err = svc.GetByID(ctx, created.ID)
	require.ErrorAs(t, err, &appErr)
	assert.Equal(t, apperror.CodeNotFound, appErr.Code)
}
