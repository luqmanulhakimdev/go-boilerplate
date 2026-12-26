package repository

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jmoiron/sqlx"

	"go-template/internal/domain"
	"go-template/pkg/apperror"
)

type itemRepository struct {
	db *sqlx.DB
}

// NewItemRepository creates a PostgreSQL-backed ItemRepository.
func NewItemRepository(db *sqlx.DB) domain.ItemRepository {
	return &itemRepository{db: db}
}

func (r *itemRepository) Create(ctx context.Context, item *domain.Item) error {
	const query = `
		INSERT INTO items (id, sku, name, description, price, stock, status, created_by, created_at, updated_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)
	`
	_, err := r.db.ExecContext(ctx, query,
		item.ID,
		item.SKU,
		item.Name,
		item.Description,
		item.Price,
		item.Stock,
		item.Status,
		item.CreatedBy,
		item.CreatedAt,
		item.UpdatedAt,
	)
	if err != nil {
		return fmt.Errorf("insert item: %w", err)
	}
	return nil
}

func (r *itemRepository) GetByID(ctx context.Context, id string) (*domain.Item, error) {
	const query = `
		SELECT id, sku, name, description, price, stock, status, created_by, created_at, updated_at, deleted_at
		FROM items
		WHERE id = $1 AND deleted_at IS NULL
	`
	var item domain.Item
	if err := r.db.GetContext(ctx, &item, query, id); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, apperror.NotFound("item not found")
		}
		return nil, fmt.Errorf("get item by id: %w", err)
	}
	return &item, nil
}

func (r *itemRepository) GetBySKU(ctx context.Context, sku string) (*domain.Item, error) {
	const query = `
		SELECT id, sku, name, description, price, stock, status, created_by, created_at, updated_at, deleted_at
		FROM items
		WHERE sku = $1 AND deleted_at IS NULL
	`
	var item domain.Item
	if err := r.db.GetContext(ctx, &item, query, sku); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, apperror.NotFound("item not found")
		}
		return nil, fmt.Errorf("get item by sku: %w", err)
	}
	return &item, nil
}

func (r *itemRepository) List(ctx context.Context, filter domain.ItemFilter) ([]domain.Item, int64, error) {
	conditions := []string{"deleted_at IS NULL"}
	args := make([]any, 0, 4)
	argIdx := 1

	if filter.Status != "" {
		conditions = append(conditions, fmt.Sprintf("status = $%d", argIdx))
		args = append(args, filter.Status)
		argIdx++
	}
	if filter.Search != "" {
		conditions = append(conditions, fmt.Sprintf("(name ILIKE $%d OR sku ILIKE $%d)", argIdx, argIdx))
		args = append(args, "%"+filter.Search+"%")
		argIdx++
	}

	whereClause := "WHERE " + strings.Join(conditions, " AND ")

	var total int64
	countQuery := fmt.Sprintf("SELECT COUNT(*) FROM items %s", whereClause)
	if err := r.db.GetContext(ctx, &total, countQuery, args...); err != nil {
		return nil, 0, fmt.Errorf("count items: %w", err)
	}

	listQuery := fmt.Sprintf(`
		SELECT id, sku, name, description, price, stock, status, created_by, created_at, updated_at, deleted_at
		FROM items
		%s
		ORDER BY created_at DESC
		LIMIT $%d OFFSET $%d
	`, whereClause, argIdx, argIdx+1)
	args = append(args, filter.Limit, filter.Offset)

	items := make([]domain.Item, 0)
	if err := r.db.SelectContext(ctx, &items, listQuery, args...); err != nil {
		return nil, 0, fmt.Errorf("list items: %w", err)
	}
	return items, total, nil
}

func (r *itemRepository) Update(ctx context.Context, item *domain.Item) error {
	const query = `
		UPDATE items
		SET name = $1, description = $2, price = $3, stock = $4, status = $5, updated_at = $6
		WHERE id = $7 AND deleted_at IS NULL
	`
	res, err := r.db.ExecContext(ctx, query,
		item.Name,
		item.Description,
		item.Price,
		item.Stock,
		item.Status,
		item.UpdatedAt,
		item.ID,
	)
	if err != nil {
		return fmt.Errorf("update item: %w", err)
	}
	rows, err := res.RowsAffected()
	if err == nil && rows == 0 {
		return apperror.NotFound("item not found")
	}
	return nil
}

func (r *itemRepository) SoftDelete(ctx context.Context, id string) error {
	const query = `
		UPDATE items
		SET deleted_at = $1, updated_at = $1
		WHERE id = $2 AND deleted_at IS NULL
	`
	res, err := r.db.ExecContext(ctx, query, time.Now().UTC(), id)
	if err != nil {
		return fmt.Errorf("soft delete item: %w", err)
	}
	rows, err := res.RowsAffected()
	if err == nil && rows == 0 {
		return apperror.NotFound("item not found")
	}
	return nil
}
