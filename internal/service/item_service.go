package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/google/uuid"

	"go-template/internal/domain"
	"go-template/internal/infrastructure/cache"
	"go-template/internal/infrastructure/messaging"
	"go-template/internal/integration/externalapi"
	"go-template/pkg/apperror"
	"go-template/pkg/header"
	"go-template/pkg/helper"
)

// CreateItemInput defines the payload to create a new item.
type CreateItemInput struct {
	SKU         string `json:"sku" binding:"required,min=3,max=64"`
	Name        string `json:"name" binding:"required,min=2,max=200"`
	Description string `json:"description" binding:"max=2000"`
	Price       int64  `json:"price" binding:"gte=0"`
	Stock       int    `json:"stock" binding:"gte=0"`
}

// UpdateItemInput defines the payload to update an existing item.
type UpdateItemInput struct {
	Name        *string `json:"name" binding:"omitempty,min=2,max=200"`
	Description *string `json:"description" binding:"omitempty,max=2000"`
	Price       *int64  `json:"price" binding:"omitempty,gte=0"`
	Stock       *int    `json:"stock" binding:"omitempty,gte=0"`
	Status      *string `json:"status" binding:"omitempty,oneof=active inactive archived"`
}

// ItemService defines CRUD business operations for items.
type ItemService interface {
	Create(ctx context.Context, input CreateItemInput) (*domain.Item, error)
	GetByID(ctx context.Context, id string) (*domain.Item, error)
	List(ctx context.Context, search, status string, p helper.Pagination) ([]domain.Item, helper.PageMeta, error)
	Update(ctx context.Context, id string, input UpdateItemInput) (*domain.Item, error)
	Delete(ctx context.Context, id string) error
	FetchExternalReference(ctx context.Context, externalID int) (*externalapi.ExternalPost, error)
}

type itemService struct {
	repo        domain.ItemRepository
	cache       cache.Store
	publisher   messaging.Publisher
	externalAPI externalapi.Client
	kafkaTopic  string
	cacheTTL    time.Duration
}

// NewItemService creates a new ItemService.
func NewItemService(
	repo domain.ItemRepository,
	cacheStore cache.Store,
	publisher messaging.Publisher,
	extClient externalapi.Client,
	kafkaTopic string,
	cacheTTL time.Duration,
) ItemService {
	if cacheTTL <= 0 {
		cacheTTL = 5 * time.Minute
	}
	return &itemService{
		repo:        repo,
		cache:       cacheStore,
		publisher:   publisher,
		externalAPI: extClient,
		kafkaTopic:  kafkaTopic,
		cacheTTL:    cacheTTL,
	}
}

func (s *itemService) Create(ctx context.Context, input CreateItemInput) (*domain.Item, error) {
	sku := strings.ToUpper(strings.TrimSpace(input.SKU))

	existing, err := s.repo.GetBySKU(ctx, sku)
	if err == nil && existing != nil {
		return nil, apperror.Conflict(fmt.Sprintf("item with SKU %q already exists", sku))
	}
	var appErr *apperror.AppError
	if err != nil && (!errors.As(err, &appErr) || appErr.Code != apperror.CodeNotFound) {
		return nil, apperror.Internal(err)
	}

	now := time.Now().UTC()
	var createdBy *string
	if uid := header.GetUserID(ctx); uid != "" {
		createdBy = helper.Ptr(uid)
	}

	item := &domain.Item{
		ID:          uuid.NewString(),
		SKU:         sku,
		Name:        strings.TrimSpace(input.Name),
		Description: strings.TrimSpace(input.Description),
		Price:       input.Price,
		Stock:       input.Stock,
		Status:      domain.ItemStatusActive,
		CreatedBy:   createdBy,
		CreatedAt:   now,
		UpdatedAt:   now,
	}

	if err := s.repo.Create(ctx, item); err != nil {
		return nil, apperror.Internal(err)
	}

	s.cacheItem(ctx, item)
	s.publishEvent(ctx, item.ID, domain.EventItemCreated, item)

	return item, nil
}

func (s *itemService) GetByID(ctx context.Context, id string) (*domain.Item, error) {
	if s.cache != nil {
		if raw, err := s.cache.Get(ctx, itemCacheKey(id)); err == nil {
			var cached domain.Item
			if unmarshalErr := json.Unmarshal(raw, &cached); unmarshalErr == nil {
				return &cached, nil
			}
		}
	}

	item, err := s.repo.GetByID(ctx, id)
	if err != nil {
		return nil, err
	}

	s.cacheItem(ctx, item)
	return item, nil
}

func (s *itemService) List(ctx context.Context, search, status string, p helper.Pagination) ([]domain.Item, helper.PageMeta, error) {
	p = p.Normalize(20, 100)
	items, total, err := s.repo.List(ctx, domain.ItemFilter{
		Search: strings.TrimSpace(search),
		Status: strings.TrimSpace(status),
		Limit:  p.PerPage,
		Offset: p.Offset(),
	})
	if err != nil {
		return nil, helper.PageMeta{}, apperror.Internal(err)
	}
	return items, helper.NewPageMeta(p.Page, p.PerPage, total), nil
}

func (s *itemService) Update(ctx context.Context, id string, input UpdateItemInput) (*domain.Item, error) {
	item, err := s.repo.GetByID(ctx, id)
	if err != nil {
		return nil, err
	}

	if input.Name != nil {
		item.Name = strings.TrimSpace(*input.Name)
	}
	if input.Description != nil {
		item.Description = strings.TrimSpace(*input.Description)
	}
	if input.Price != nil {
		item.Price = *input.Price
	}
	if input.Stock != nil {
		item.Stock = *input.Stock
	}
	if input.Status != nil {
		item.Status = *input.Status
	}
	item.UpdatedAt = time.Now().UTC()

	if err := s.repo.Update(ctx, item); err != nil {
		return nil, err
	}

	if s.cache != nil {
		_ = s.cache.Delete(ctx, itemCacheKey(id))
	}
	s.publishEvent(ctx, item.ID, domain.EventItemUpdated, item)

	return item, nil
}

func (s *itemService) Delete(ctx context.Context, id string) error {
	if err := s.repo.SoftDelete(ctx, id); err != nil {
		return err
	}

	if s.cache != nil {
		_ = s.cache.Delete(ctx, itemCacheKey(id))
	}
	s.publishEvent(ctx, id, domain.EventItemDeleted, map[string]string{"id": id})

	return nil
}

func (s *itemService) FetchExternalReference(ctx context.Context, externalID int) (*externalapi.ExternalPost, error) {
	if s.externalAPI == nil {
		return nil, apperror.ServiceUnavailable("external api client is not configured")
	}
	post, err := s.externalAPI.GetPost(ctx, externalID)
	if err != nil {
		return nil, apperror.ServiceUnavailable("failed to fetch external reference", err)
	}
	return post, nil
}

func (s *itemService) cacheItem(ctx context.Context, item *domain.Item) {
	if s.cache == nil {
		return
	}
	if raw, err := json.Marshal(item); err == nil {
		if err := s.cache.Set(ctx, itemCacheKey(item.ID), raw, s.cacheTTL); err != nil {
			slog.WarnContext(ctx, "failed to cache item", slog.String("item_id", item.ID), slog.Any("error", err))
		}
	}
}

func (s *itemService) publishEvent(ctx context.Context, key, eventType string, payload any) {
	if s.publisher == nil {
		return
	}
	if err := s.publisher.Publish(ctx, s.kafkaTopic, key, eventType, payload); err != nil {
		slog.ErrorContext(ctx, "failed to publish item event",
			slog.String("event_type", eventType),
			slog.String("item_id", key),
			slog.Any("error", err),
		)
	}
}

func itemCacheKey(id string) string {
	return "items:id:" + id
}
