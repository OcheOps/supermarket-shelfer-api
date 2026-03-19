package service

import (
	"context"
	"fmt"
	"log/slog"

	"github.com/google/uuid"
	"github.com/supermarket-shelfer/shelfer-api/internal/auth"
	"github.com/supermarket-shelfer/shelfer-api/internal/domain"
	"github.com/supermarket-shelfer/shelfer-api/internal/platform/id"
	"github.com/supermarket-shelfer/shelfer-api/internal/platform/timeutil"
	"github.com/supermarket-shelfer/shelfer-api/internal/repository"
	"github.com/supermarket-shelfer/shelfer-api/internal/types"
)

type AuthService struct {
	users         *repository.UserRepository
	refreshTokens *repository.RefreshTokenRepository
	activity      *repository.ActivityRepository
	jwt           *auth.JWTManager
	log           *slog.Logger
}

func NewAuthService(users *repository.UserRepository, refreshTokens *repository.RefreshTokenRepository, activity *repository.ActivityRepository, jwt *auth.JWTManager, log *slog.Logger) *AuthService {
	return &AuthService{users: users, refreshTokens: refreshTokens, activity: activity, jwt: jwt, log: log}
}

type LoginRequest struct {
	Email    string `json:"email"`
	Password string `json:"password"`
}

type LoginResponse struct {
	AccessToken  string `json:"access_token"`
	RefreshToken string `json:"refresh_token"`
}

func (s *AuthService) Login(ctx context.Context, req LoginRequest) (*LoginResponse, error) {
	user, err := s.users.GetByEmail(ctx, req.Email)
	if err != nil {
		return nil, types.ErrUnauthorized
	}

	if !user.IsActive {
		return nil, types.ErrUnauthorized
	}

	if !auth.CheckPassword(user.PasswordHash, req.Password) {
		return nil, types.ErrUnauthorized
	}

	pair, err := s.jwt.GenerateTokenPair(user)
	if err != nil {
		return nil, fmt.Errorf("generate tokens: %w", err)
	}

	// Store hashed refresh token
	if err := s.storeRefreshToken(ctx, user.ID, pair.RefreshToken); err != nil {
		s.log.Error("failed to store refresh token", "error", err)
	}

	s.log.Info("user logged in", "user_id", user.ID, "tenant_id", user.TenantID)

	// Activity log
	if s.activity != nil {
		s.activity.Log(ctx, user.TenantID, user.ID, user.Name, string(user.Role), "login", "User logged in")
	}

	return &LoginResponse{
		AccessToken:  pair.AccessToken,
		RefreshToken: pair.RefreshToken,
	}, nil
}

type RefreshRequest struct {
	RefreshToken string `json:"refresh_token"`
}

func (s *AuthService) Refresh(ctx context.Context, req RefreshRequest) (*LoginResponse, error) {
	claims, err := s.jwt.ValidateToken(req.RefreshToken)
	if err != nil {
		return nil, types.ErrUnauthorized
	}

	// Look up the stored refresh token by hash
	tokenHash := auth.HashToken(req.RefreshToken)
	storedToken, err := s.refreshTokens.GetByHash(ctx, tokenHash)
	if err != nil {
		return nil, types.ErrUnauthorized
	}

	if !storedToken.IsValid() {
		return nil, types.ErrUnauthorized
	}

	userID, err := uuid.Parse(claims.Subject)
	if err != nil {
		return nil, types.ErrUnauthorized
	}

	user, err := s.users.GetByID(ctx, claims.TenantID, userID)
	if err != nil {
		return nil, types.ErrUnauthorized
	}

	if !user.IsActive {
		return nil, types.ErrUnauthorized
	}

	// Generate new pair
	pair, err := s.jwt.GenerateTokenPair(user)
	if err != nil {
		return nil, fmt.Errorf("generate tokens: %w", err)
	}

	// Store new refresh token
	newTokenRecord, err := s.storeRefreshTokenRecord(ctx, user.ID, pair.RefreshToken)
	if err != nil {
		s.log.Error("failed to store new refresh token", "error", err)
	}

	// Revoke old token (rotation)
	var replacedByID *uuid.UUID
	if newTokenRecord != nil {
		replacedByID = &newTokenRecord.ID
	}
	if err := s.refreshTokens.Revoke(ctx, storedToken.ID, replacedByID); err != nil {
		s.log.Error("failed to revoke old refresh token", "error", err)
	}

	return &LoginResponse{
		AccessToken:  pair.AccessToken,
		RefreshToken: pair.RefreshToken,
	}, nil
}

func (s *AuthService) storeRefreshToken(ctx context.Context, userID uuid.UUID, rawToken string) error {
	_, err := s.storeRefreshTokenRecord(ctx, userID, rawToken)
	return err
}

func (s *AuthService) storeRefreshTokenRecord(ctx context.Context, userID uuid.UUID, rawToken string) (*domain.RefreshToken, error) {
	now := timeutil.Now()
	rt := &domain.RefreshToken{
		ID:        id.New(),
		UserID:    userID,
		TokenHash: auth.HashToken(rawToken),
		ExpiresAt: now.Add(s.jwt.RefreshTokenTTL()),
		CreatedAt: now,
	}

	if err := s.refreshTokens.Create(ctx, rt); err != nil {
		return nil, fmt.Errorf("store refresh token: %w", err)
	}
	return rt, nil
}
