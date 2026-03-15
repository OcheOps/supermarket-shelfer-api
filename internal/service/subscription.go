package service

import (
	"context"
	"fmt"
	"log/slog"

	"github.com/google/uuid"
	"github.com/supermarket-shelfer/shelfer-api/internal/domain"
	"github.com/supermarket-shelfer/shelfer-api/internal/platform/timeutil"
	"github.com/supermarket-shelfer/shelfer-api/internal/repository"
)

type SubscriptionService struct {
	subscriptions *repository.SubscriptionRepository
	audit         *AuditService
	log           *slog.Logger
}

func NewSubscriptionService(subscriptions *repository.SubscriptionRepository, audit *AuditService, log *slog.Logger) *SubscriptionService {
	return &SubscriptionService{subscriptions: subscriptions, audit: audit, log: log}
}

func (s *SubscriptionService) Get(ctx context.Context, tenantID uuid.UUID) (*domain.Subscription, error) {
	return s.subscriptions.GetByTenantID(ctx, tenantID)
}

type UpdateSubscriptionRequest struct {
	TenantID uuid.UUID                 `json:"-"`
	ActorID  uuid.UUID                 `json:"-"`
	Tier     domain.SubscriptionTier   `json:"tier"`
	Status   domain.SubscriptionStatus `json:"status"`
}

func (s *SubscriptionService) Update(ctx context.Context, req UpdateSubscriptionRequest) (*domain.Subscription, error) {
	sub, err := s.subscriptions.GetByTenantID(ctx, req.TenantID)
	if err != nil {
		return nil, fmt.Errorf("get subscription: %w", err)
	}

	if req.Tier != "" {
		maxBranches, maxUsers, features := domain.DefaultSubscription(req.Tier)
		sub.Tier = req.Tier
		sub.MaxBranches = maxBranches
		sub.MaxUsers = maxUsers
		sub.FeaturesJSON = features
	}

	if req.Status != "" {
		sub.Status = req.Status
	}

	sub.UpdatedAt = timeutil.Now()

	if err := s.subscriptions.Update(ctx, sub); err != nil {
		return nil, fmt.Errorf("update subscription: %w", err)
	}

	s.log.Info("subscription updated", "tenant_id", req.TenantID, "tier", sub.Tier)
	s.audit.Record(ctx, req.TenantID, req.ActorID, "subscription.updated", "subscription", sub.ID.String(),
		map[string]string{"tier": string(sub.Tier), "status": string(sub.Status)})
	return sub, nil
}
