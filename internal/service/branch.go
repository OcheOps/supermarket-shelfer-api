package service

import (
	"context"
	"fmt"
	"log/slog"

	"github.com/google/uuid"
	"github.com/supermarket-shelfer/shelfer-api/internal/domain"
	"github.com/supermarket-shelfer/shelfer-api/internal/platform/id"
	"github.com/supermarket-shelfer/shelfer-api/internal/platform/timeutil"
	"github.com/supermarket-shelfer/shelfer-api/internal/repository"
	"github.com/supermarket-shelfer/shelfer-api/internal/types"
)

type BranchService struct {
	branches      *repository.BranchRepository
	subscriptions *repository.SubscriptionRepository
	audit         *AuditService
	log           *slog.Logger
}

func NewBranchService(branches *repository.BranchRepository, subscriptions *repository.SubscriptionRepository, audit *AuditService, log *slog.Logger) *BranchService {
	return &BranchService{branches: branches, subscriptions: subscriptions, audit: audit, log: log}
}

type CreateBranchRequest struct {
	TenantID uuid.UUID `json:"-"`
	ActorID  uuid.UUID `json:"-"`
	Name     string    `json:"name"`
	Code     string    `json:"code"`
	Address  string    `json:"address"`
}

func (s *BranchService) Create(ctx context.Context, req CreateBranchRequest) (*domain.Branch, error) {
	sub, err := s.subscriptions.GetByTenantID(ctx, req.TenantID)
	if err != nil {
		return nil, fmt.Errorf("get subscription: %w", err)
	}

	count, err := s.branches.CountByTenant(ctx, req.TenantID)
	if err != nil {
		return nil, fmt.Errorf("count branches: %w", err)
	}

	if !sub.CanAddBranch(count) {
		return nil, types.ErrSubscriptionLimit
	}

	now := timeutil.Now()
	branch := &domain.Branch{
		ID:        id.New(),
		TenantID:  req.TenantID,
		Name:      req.Name,
		Code:      req.Code,
		Address:   req.Address,
		IsActive:  true,
		CreatedAt: now,
		UpdatedAt: now,
	}

	if err := s.branches.Create(ctx, branch); err != nil {
		return nil, fmt.Errorf("create branch: %w", err)
	}

	s.log.Info("branch created", "branch_id", branch.ID, "tenant_id", req.TenantID)
	s.audit.Record(ctx, req.TenantID, req.ActorID, "branch.created", "branch", branch.ID.String(), map[string]string{"code": req.Code})
	return branch, nil
}

func (s *BranchService) GetByID(ctx context.Context, tenantID, branchID uuid.UUID) (*domain.Branch, error) {
	return s.branches.GetByID(ctx, tenantID, branchID)
}

func (s *BranchService) List(ctx context.Context, tenantID uuid.UUID, activeOnly bool, params types.PaginationParams) ([]domain.Branch, int, error) {
	return s.branches.ListByTenant(ctx, tenantID, activeOnly, params)
}

func (s *BranchService) Deactivate(ctx context.Context, tenantID, actorID, branchID uuid.UUID) error {
	if err := s.branches.Deactivate(ctx, tenantID, branchID); err != nil {
		return err
	}
	s.audit.Record(ctx, tenantID, actorID, "branch.deactivated", "branch", branchID.String(), nil)
	return nil
}
