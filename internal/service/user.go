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

type UserService struct {
	users         *repository.UserRepository
	subscriptions *repository.SubscriptionRepository
	audit         *AuditService
	log           *slog.Logger
}

func NewUserService(users *repository.UserRepository, subscriptions *repository.SubscriptionRepository, audit *AuditService, log *slog.Logger) *UserService {
	return &UserService{users: users, subscriptions: subscriptions, audit: audit, log: log}
}

type CreateUserRequest struct {
	TenantID uuid.UUID   `json:"-"`
	ActorID  uuid.UUID   `json:"-"`
	Name     string      `json:"name"`
	Email    string      `json:"email"`
	Password string      `json:"password"`
	Role     domain.Role `json:"role"`
	BranchID *uuid.UUID  `json:"branch_id"`
}

func (s *UserService) Create(ctx context.Context, req CreateUserRequest) (*domain.User, error) {
	sub, err := s.subscriptions.GetByTenantID(ctx, req.TenantID)
	if err != nil {
		return nil, fmt.Errorf("get subscription: %w", err)
	}

	count, err := s.users.CountByTenant(ctx, req.TenantID)
	if err != nil {
		return nil, fmt.Errorf("count users: %w", err)
	}

	if !sub.CanAddUser(count) {
		return nil, types.ErrSubscriptionLimit
	}

	passwordHash, err := auth.HashPassword(req.Password)
	if err != nil {
		return nil, fmt.Errorf("hash password: %w", err)
	}

	now := timeutil.Now()
	user := &domain.User{
		ID:           id.New(),
		TenantID:     req.TenantID,
		BranchID:     req.BranchID,
		Name:         req.Name,
		Email:        req.Email,
		PasswordHash: passwordHash,
		Role:         req.Role,
		IsActive:     true,
		CreatedAt:    now,
		UpdatedAt:    now,
	}

	if err := s.users.Create(ctx, user); err != nil {
		return nil, fmt.Errorf("create user: %w", err)
	}

	s.log.Info("user created", "user_id", user.ID, "tenant_id", req.TenantID)
	s.audit.Record(ctx, req.TenantID, req.ActorID, "user.created", "user", user.ID.String(), map[string]string{"role": string(req.Role)})
	return user, nil
}

func (s *UserService) GetByID(ctx context.Context, tenantID, userID uuid.UUID) (*domain.User, error) {
	return s.users.GetByID(ctx, tenantID, userID)
}

func (s *UserService) List(ctx context.Context, tenantID uuid.UUID, activeOnly bool, params types.PaginationParams) ([]domain.User, int, error) {
	return s.users.ListByTenant(ctx, tenantID, activeOnly, params)
}

type UpdateUserRoleRequest struct {
	TenantID uuid.UUID   `json:"-"`
	ActorID  uuid.UUID   `json:"-"`
	UserID   uuid.UUID   `json:"-"`
	Role     domain.Role `json:"role"`
}

func (s *UserService) UpdateRole(ctx context.Context, req UpdateUserRoleRequest) error {
	if err := s.users.UpdateRole(ctx, req.TenantID, req.UserID, req.Role); err != nil {
		return err
	}
	s.audit.Record(ctx, req.TenantID, req.ActorID, "user.role_updated", "user", req.UserID.String(), map[string]string{"new_role": string(req.Role)})
	return nil
}

type ChangePasswordRequest struct {
	TenantID    uuid.UUID `json:"-"`
	ActorID     uuid.UUID `json:"-"`
	UserID      uuid.UUID `json:"-"`
	NewPassword string    `json:"new_password"`
}

func (s *UserService) ChangePassword(ctx context.Context, req ChangePasswordRequest) error {
	hash, err := auth.HashPassword(req.NewPassword)
	if err != nil {
		return fmt.Errorf("hash password: %w", err)
	}
	if err := s.users.UpdatePassword(ctx, req.TenantID, req.UserID, hash); err != nil {
		return err
	}
	s.audit.Record(ctx, req.TenantID, req.ActorID, "user.password_changed", "user", req.UserID.String(), nil)
	return nil
}

func (s *UserService) Deactivate(ctx context.Context, tenantID, actorID, userID uuid.UUID) error {
	if err := s.users.Deactivate(ctx, tenantID, userID); err != nil {
		return err
	}
	s.audit.Record(ctx, tenantID, actorID, "user.deactivated", "user", userID.String(), nil)
	return nil
}
