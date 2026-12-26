package repository

import (
	"context"
	"database/sql"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/jmoiron/sqlx"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"go-template/internal/domain"
	"go-template/pkg/apperror"
)

func TestItemRepository_CRUD(t *testing.T) {
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	defer func() { _ = db.Close() }()

	sqlxDB := sqlx.NewDb(db, "pgx")
	repo := NewItemRepository(sqlxDB)
	ctx := context.Background()
	now := time.Now().UTC()

	// Create
	mock.ExpectExec("INSERT INTO items").
		WillReturnResult(sqlmock.NewResult(1, 1))

	err = repo.Create(ctx, &domain.Item{
		ID:        "item-1",
		SKU:       "SKU-001",
		Name:      "Keyboard",
		Price:     150000,
		Stock:     10,
		Status:    domain.ItemStatusActive,
		CreatedAt: now,
		UpdatedAt: now,
	})
	require.NoError(t, err)

	// GetByID found
	rows := sqlmock.NewRows([]string{"id", "sku", "name", "description", "price", "stock", "status", "created_by", "created_at", "updated_at", "deleted_at"}).
		AddRow("item-1", "SKU-001", "Keyboard", "", 150000, 10, "active", nil, now, now, nil)
	mock.ExpectQuery("SELECT id, sku, name").
		WithArgs("item-1").
		WillReturnRows(rows)

	item, err := repo.GetByID(ctx, "item-1")
	require.NoError(t, err)
	assert.Equal(t, "SKU-001", item.SKU)

	// GetByID not found
	mock.ExpectQuery("SELECT id, sku, name").
		WithArgs("missing").
		WillReturnError(sql.ErrNoRows)

	_, err = repo.GetByID(ctx, "missing")
	var appErr *apperror.AppError
	require.ErrorAs(t, err, &appErr)
	assert.Equal(t, apperror.CodeNotFound, appErr.Code)

	// SoftDelete
	mock.ExpectExec("UPDATE items").
		WillReturnResult(sqlmock.NewResult(0, 1))
	require.NoError(t, repo.SoftDelete(ctx, "item-1"))

	require.NoError(t, mock.ExpectationsWereMet())
}
