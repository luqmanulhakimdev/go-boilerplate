package service

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"go-template/internal/domain"
	"go-template/pkg/apperror"
	"go-template/pkg/helper"
	"go-template/pkg/jwt"
)

type memUserRepo struct {
	users map[string]*domain.User
}

func newMemUserRepo() *memUserRepo {
	return &memUserRepo{users: make(map[string]*domain.User)}
}

func (m *memUserRepo) Create(_ context.Context, user *domain.User) error {
	cp := *user
	m.users[user.ID] = &cp
	return nil
}

func (m *memUserRepo) GetByID(_ context.Context, id string) (*domain.User, error) {
	u, ok := m.users[id]
	if !ok {
		return nil, apperror.NotFound("user not found")
	}
	cp := *u
	return &cp, nil
}

func (m *memUserRepo) GetByEmail(_ context.Context, email string) (*domain.User, error) {
	for _, u := range m.users {
		if u.Email == email {
			cp := *u
			return &cp, nil
		}
	}
	return nil, apperror.NotFound("user not found")
}

func (m *memUserRepo) List(_ context.Context, limit, offset int) ([]domain.User, int64, error) {
	all := make([]domain.User, 0, len(m.users))
	for _, u := range m.users {
		all = append(all, *u)
	}
	total := int64(len(all))
	if offset >= len(all) {
		return []domain.User{}, total, nil
	}
	end := offset + limit
	if end > len(all) {
		end = len(all)
	}
	return all[offset:end], total, nil
}

func TestAuthService_RegisterLoginRefresh(t *testing.T) {
	repo := newMemUserRepo()
	jwtMgr := jwt.NewManager("test-secret", "go-template", time.Minute, time.Hour)
	svc := NewAuthService(repo, jwtMgr)
	ctx := context.Background()

	// Register
	res, err := svc.Register(ctx, RegisterInput{
		Name:     "Alice",
		Email:    "ALICE@example.com",
		Password: "password123",
	})
	require.NoError(t, err)
	assert.Equal(t, "alice@example.com", res.User.Email)
	assert.Equal(t, domain.RoleUser, res.User.Role)
	assert.NotEmpty(t, res.Tokens.AccessToken)

	// Duplicate register returns Conflict
	_, err = svc.Register(ctx, RegisterInput{
		Name:     "Alice 2",
		Email:    "alice@example.com",
		Password: "password123",
	})
	var appErr *apperror.AppError
	require.ErrorAs(t, err, &appErr)
	assert.Equal(t, apperror.CodeConflict, appErr.Code)

	// Login success
	loginRes, err := svc.Login(ctx, LoginInput{
		Email:    "alice@example.com",
		Password: "password123",
	})
	require.NoError(t, err)
	assert.Equal(t, res.User.ID, loginRes.User.ID)

	// Login wrong password
	_, err = svc.Login(ctx, LoginInput{
		Email:    "alice@example.com",
		Password: "wrongpassword",
	})
	require.ErrorAs(t, err, &appErr)
	assert.Equal(t, apperror.CodeUnauthorized, appErr.Code)

	// Refresh token
	refreshed, err := svc.RefreshToken(ctx, loginRes.Tokens.RefreshToken)
	require.NoError(t, err)
	assert.NotEmpty(t, refreshed.AccessToken)

	// List users
	users, meta, err := svc.ListUsers(ctx, helper.Pagination{Page: 1, PerPage: 10})
	require.NoError(t, err)
	assert.Len(t, users, 1)
	assert.Equal(t, int64(1), meta.TotalItems)
}
