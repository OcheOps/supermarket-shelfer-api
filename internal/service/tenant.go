package service

import (
	"context"
	"fmt"
	"log/slog"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/supermarket-shelfer/shelfer-api/internal/auth"
	"github.com/supermarket-shelfer/shelfer-api/internal/domain"
	"github.com/supermarket-shelfer/shelfer-api/internal/platform/db"
	"github.com/supermarket-shelfer/shelfer-api/internal/platform/id"
	"github.com/supermarket-shelfer/shelfer-api/internal/platform/timeutil"
	"github.com/supermarket-shelfer/shelfer-api/internal/repository"
	"github.com/supermarket-shelfer/shelfer-api/internal/types"
)

type TenantService struct {
	tenants       *repository.TenantRepository
	subscriptions *repository.SubscriptionRepository
	users         *repository.UserRepository
	audit         *AuditService
	txm           *db.TxManager
	log           *slog.Logger
}

func NewTenantService(
	tenants *repository.TenantRepository,
	subscriptions *repository.SubscriptionRepository,
	users *repository.UserRepository,
	audit *AuditService,
	txm *db.TxManager,
	log *slog.Logger,
) *TenantService {
	return &TenantService{tenants: tenants, subscriptions: subscriptions, users: users, audit: audit, txm: txm, log: log}
}

type CreateTenantRequest struct {
	Name          string                  `json:"name"`
	OwnerName     string                  `json:"owner_name"`
	OwnerEmail    string                  `json:"owner_email"`
	OwnerPassword string                  `json:"owner_password"`
	Tier          domain.SubscriptionTier `json:"tier"`
}

type CreateTenantResponse struct {
	Tenant       domain.Tenant       `json:"tenant"`
	Subscription domain.Subscription `json:"subscription"`
	Owner        domain.User         `json:"owner"`
}

// Create provisions a new tenant with subscription and owner atomically.
func (s *TenantService) Create(ctx context.Context, req CreateTenantRequest) (*CreateTenantResponse, error) {
	now := timeutil.Now()

	if req.Tier == "" {
		req.Tier = domain.TierSingle
	}

	passwordHash, err := auth.HashPassword(req.OwnerPassword)
	if err != nil {
		return nil, fmt.Errorf("hash password: %w", err)
	}

	tenant := domain.Tenant{
		ID: id.New(), Name: req.Name, CreatedAt: now, UpdatedAt: now,
	}

	maxBranches, maxUsers, features := domain.DefaultSubscription(req.Tier)
	sub := domain.Subscription{
		ID: id.New(), TenantID: tenant.ID, Tier: req.Tier, Status: domain.SubscriptionActive,
		MaxBranches: maxBranches, MaxUsers: maxUsers, FeaturesJSON: features,
		CreatedAt: now, UpdatedAt: now,
	}

	owner := domain.User{
		ID: id.New(), TenantID: tenant.ID, Name: req.OwnerName, Email: req.OwnerEmail,
		PasswordHash: passwordHash, Role: domain.RoleOwner, IsActive: true,
		CreatedAt: now, UpdatedAt: now,
	}

	err = s.txm.RunInTx(ctx, func(tx pgx.Tx) error {
		txTenants := repository.NewTenantRepository(tx)
		txSubs := repository.NewSubscriptionRepository(tx)
		txUsers := repository.NewUserRepository(tx)
		txAudit := repository.NewAuditRepository(tx)

		if err := txTenants.Create(ctx, &tenant); err != nil {
			return fmt.Errorf("create tenant: %w", err)
		}

		if err := txSubs.Create(ctx, &sub); err != nil {
			return fmt.Errorf("create subscription: %w", err)
		}

		if err := txUsers.Create(ctx, &owner); err != nil {
			if strings.Contains(err.Error(), "duplicate") || strings.Contains(err.Error(), "23505") {
				return types.ErrConflict
			}
			return fmt.Errorf("create owner: %w", err)
		}

		// Audit within the same transaction
		auditSvc := NewAuditService(txAudit, s.log)
		auditSvc.Record(ctx, tenant.ID, owner.ID, "tenant.created", "tenant", tenant.ID.String(), map[string]string{"tier": string(req.Tier)})

		return nil
	})
	if err != nil {
		return nil, err
	}

	s.log.Info("tenant created", "tenant_id", tenant.ID, "tier", req.Tier)

	return &CreateTenantResponse{
		Tenant:       tenant,
		Subscription: sub,
		Owner:        owner,
	}, nil
}

func (s *TenantService) GetByID(ctx context.Context, tenantID uuid.UUID) (*domain.Tenant, error) {
	return s.tenants.GetByID(ctx, tenantID)
}
