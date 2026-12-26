package service

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/google/uuid"

	"go-template/internal/domain"
	"go-template/pkg/apperror"
	"go-template/pkg/helper"
	"go-template/pkg/jwt"
)

// RegisterInput holds data for user registration.
type RegisterInput struct {
	Name     string `json:"name" binding:"required,min=2,max=150"`
	Email    string `json:"email" binding:"required,email,max=255"`
	Password string `json:"password" binding:"required,min=8,max=72"`
}

// LoginInput holds credentials for login.
type LoginInput struct {
	Email    string `json:"email" binding:"required,email"`
	Password string `json:"password" binding:"required"`
}

// RefreshInput holds a refresh token payload.
type RefreshInput struct {
	RefreshToken string `json:"refresh_token" binding:"required"`
}

// AuthResult combines the authenticated user with their JWT token pair.
type AuthResult struct {
	User   *domain.User   `json:"user"`
	Tokens *jwt.TokenPair `json:"tokens"`
}

// AuthService defines authentication and user authorization use cases.
type AuthService interface {
	Register(ctx context.Context, input RegisterInput) (*AuthResult, error)
	Login(ctx context.Context, input LoginInput) (*AuthResult, error)
	RefreshToken(ctx context.Context, refreshToken string) (*jwt.TokenPair, error)
	GetProfile(ctx context.Context, userID string) (*domain.User, error)
	ListUsers(ctx context.Context, p helper.Pagination) ([]domain.User, helper.PageMeta, error)
}

type authService struct {
	userRepo domain.UserRepository
	jwtMgr   *jwt.Manager
}

// NewAuthService constructs a new AuthService.
func NewAuthService(userRepo domain.UserRepository, jwtMgr *jwt.Manager) AuthService {
	return &authService{
		userRepo: userRepo,
		jwtMgr:   jwtMgr,
	}
}

func (s *authService) Register(ctx context.Context, input RegisterInput) (*AuthResult, error) {
	email := strings.ToLower(strings.TrimSpace(input.Email))

	existing, err := s.userRepo.GetByEmail(ctx, email)
	if err == nil && existing != nil {
		return nil, apperror.Conflict("email is already registered")
	}
	var appErr *apperror.AppError
	if err != nil && (!errors.As(err, &appErr) || appErr.Code != apperror.CodeNotFound) {
		return nil, apperror.Internal(err)
	}

	hash, err := helper.HashPassword(input.Password)
	if err != nil {
		return nil, apperror.Internal(err)
	}

	now := time.Now().UTC()
	user := &domain.User{
		ID:           uuid.NewString(),
		Name:         strings.TrimSpace(input.Name),
		Email:        email,
		PasswordHash: hash,
		Role:         domain.RoleUser,
		IsActive:     true,
		CreatedAt:    now,
		UpdatedAt:    now,
	}

	if err := s.userRepo.Create(ctx, user); err != nil {
		return nil, apperror.Internal(err)
	}

	tokens, err := s.jwtMgr.GenerateTokenPair(user.ID, user.Email, user.Role)
	if err != nil {
		return nil, apperror.Internal(err)
	}

	return &AuthResult{User: user, Tokens: tokens}, nil
}

func (s *authService) Login(ctx context.Context, input LoginInput) (*AuthResult, error) {
	email := strings.ToLower(strings.TrimSpace(input.Email))

	user, err := s.userRepo.GetByEmail(ctx, email)
	if err != nil {
		var appErr *apperror.AppError
		if errors.As(err, &appErr) && appErr.Code == apperror.CodeNotFound {
			return nil, apperror.Unauthorized("invalid email or password")
		}
		return nil, apperror.Internal(err)
	}

	if !user.IsActive {
		return nil, apperror.Forbidden("user account is inactive")
	}

	if !helper.CheckPassword(user.PasswordHash, input.Password) {
		return nil, apperror.Unauthorized("invalid email or password")
	}

	tokens, err := s.jwtMgr.GenerateTokenPair(user.ID, user.Email, user.Role)
	if err != nil {
		return nil, apperror.Internal(err)
	}

	return &AuthResult{User: user, Tokens: tokens}, nil
}

func (s *authService) RefreshToken(ctx context.Context, refreshToken string) (*jwt.TokenPair, error) {
	claims, err := s.jwtMgr.Verify(refreshToken, jwt.TokenTypeRefresh)
	if err != nil {
		return nil, apperror.Unauthorized("invalid or expired refresh token", err)
	}

	user, err := s.userRepo.GetByID(ctx, claims.UserID)
	if err != nil {
		return nil, apperror.Unauthorized("user no longer exists")
	}
	if !user.IsActive {
		return nil, apperror.Forbidden("user account is inactive")
	}

	tokens, err := s.jwtMgr.GenerateTokenPair(user.ID, user.Email, user.Role)
	if err != nil {
		return nil, apperror.Internal(err)
	}
	return tokens, nil
}

func (s *authService) GetProfile(ctx context.Context, userID string) (*domain.User, error) {
	return s.userRepo.GetByID(ctx, userID)
}

func (s *authService) ListUsers(ctx context.Context, p helper.Pagination) ([]domain.User, helper.PageMeta, error) {
	p = p.Normalize(20, 100)
	users, total, err := s.userRepo.List(ctx, p.PerPage, p.Offset())
	if err != nil {
		return nil, helper.PageMeta{}, apperror.Internal(err)
	}
	meta := helper.NewPageMeta(p.Page, p.PerPage, total)
	return users, meta, nil
}
