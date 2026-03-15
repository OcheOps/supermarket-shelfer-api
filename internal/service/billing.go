package service

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/supermarket-shelfer/shelfer-api/internal/domain"
	"github.com/supermarket-shelfer/shelfer-api/internal/platform/db"
	"github.com/supermarket-shelfer/shelfer-api/internal/platform/id"
	"github.com/supermarket-shelfer/shelfer-api/internal/platform/timeutil"
	"github.com/supermarket-shelfer/shelfer-api/internal/repository"
	"github.com/supermarket-shelfer/shelfer-api/internal/types"
)

// TierPricing maps subscription tiers to their price in NGN.
var TierPricing = map[domain.SubscriptionTier]float64{
	domain.TierSingle:      15000,
	domain.TierMultiBranch: 50000,
}

// SubscriptionDuration is the default period granted on payment.
const SubscriptionDuration = 30 * 24 * time.Hour // 30 days

type BillingService struct {
	payments      *repository.PaymentRequestRepository
	subscriptions *repository.SubscriptionRepository
	audit         *AuditService
	txm           *db.TxManager
	log           *slog.Logger
}

func NewBillingService(
	payments *repository.PaymentRequestRepository,
	subscriptions *repository.SubscriptionRepository,
	audit *AuditService,
	txm *db.TxManager,
	log *slog.Logger,
) *BillingService {
	return &BillingService{payments: payments, subscriptions: subscriptions, audit: audit, txm: txm, log: log}
}

// --- Owner endpoints ---

type CreatePaymentRequestInput struct {
	TenantID      uuid.UUID                  `json:"-"`
	ActorID       uuid.UUID                  `json:"-"`
	RequestedTier domain.SubscriptionTier    `json:"requested_tier"`
	RequestType   domain.PaymentRequestType  `json:"request_type"`
	PaymentMethod string                     `json:"payment_method"`
	PaymentRef    string                     `json:"payment_reference"`
	Notes         string                     `json:"notes"`
}

func (s *BillingService) CreateRequest(ctx context.Context, req CreatePaymentRequestInput) (*domain.PaymentRequest, error) {
	if !req.RequestType.IsValid() {
		return nil, types.ErrInvalidRequestType
	}
	if req.RequestedTier != domain.TierSingle && req.RequestedTier != domain.TierMultiBranch {
		return nil, types.ErrInvalidRequestedTier
	}
	if req.PaymentMethod == "" {
		return nil, fmt.Errorf("%w: payment_method is required", types.ErrInvalidInput)
	}

	// Check for duplicate pending request of same type
	hasPending, err := s.payments.HasPendingByType(ctx, req.TenantID, req.RequestType)
	if err != nil {
		return nil, fmt.Errorf("check pending: %w", err)
	}
	if hasPending {
		return nil, types.ErrPaymentRequestPending
	}

	// Resolve price
	amount, ok := TierPricing[req.RequestedTier]
	if !ok {
		return nil, types.ErrInvalidRequestedTier
	}

	// Link to current subscription if it exists
	sub, _ := s.subscriptions.GetByTenantID(ctx, req.TenantID)
	var subID *uuid.UUID
	if sub != nil {
		subID = &sub.ID
	}

	now := timeutil.Now()
	pr := &domain.PaymentRequest{
		ID:                id.New(),
		TenantID:          req.TenantID,
		SubscriptionID:    subID,
		RequestedTier:     req.RequestedTier,
		RequestType:       req.RequestType,
		Status:            domain.PaymentPending,
		Amount:            amount,
		Currency:          "NGN",
		PaymentMethod:     req.PaymentMethod,
		PaymentReference:  req.PaymentRef,
		Notes:             req.Notes,
		RequestedByUserID: req.ActorID,
		CreatedAt:         now,
		UpdatedAt:         now,
	}

	if err := s.payments.Create(ctx, pr); err != nil {
		return nil, fmt.Errorf("create payment request: %w", err)
	}

	s.log.Info("payment request created", "id", pr.ID, "tenant_id", req.TenantID, "type", req.RequestType)
	s.audit.Record(ctx, req.TenantID, req.ActorID, "billing.request_created", "payment_request", pr.ID.String(),
		map[string]any{"tier": req.RequestedTier, "type": req.RequestType, "amount": amount})

	return pr, nil
}

func (s *BillingService) GetRequestForTenant(ctx context.Context, tenantID, requestID uuid.UUID) (*domain.PaymentRequest, error) {
	return s.payments.GetByIDForTenant(ctx, tenantID, requestID)
}

func (s *BillingService) ListRequestsForTenant(ctx context.Context, tenantID uuid.UUID, params types.PaginationParams) ([]domain.PaymentRequest, int, error) {
	return s.payments.ListByTenant(ctx, tenantID, params)
}

// --- Superadmin endpoints ---

func (s *BillingService) GetRequest(ctx context.Context, requestID uuid.UUID) (*domain.PaymentRequest, error) {
	return s.payments.GetByID(ctx, requestID)
}

func (s *BillingService) ListAllRequests(ctx context.Context, statusFilter string, params types.PaginationParams) ([]domain.PaymentRequest, int, error) {
	return s.payments.ListAll(ctx, statusFilter, params)
}

type MarkPaidInput struct {
	RequestID   uuid.UUID `json:"-"`
	ReviewerID  uuid.UUID `json:"-"`
	PaymentRef  string    `json:"payment_reference"`
	ReviewNotes string    `json:"review_notes"`
}

// MarkPaid transitions a pending request to paid and activates the subscription, all in one transaction.
func (s *BillingService) MarkPaid(ctx context.Context, req MarkPaidInput) (*domain.PaymentRequest, error) {
	var result *domain.PaymentRequest

	err := s.txm.RunInTx(ctx, func(tx pgx.Tx) error {
		txPayments := repository.NewPaymentRequestRepository(tx)
		txSubs := repository.NewSubscriptionRepository(tx)
		txAudit := repository.NewAuditRepository(tx)

		pr, err := txPayments.GetByID(ctx, req.RequestID)
		if err != nil {
			return err
		}

		if pr.Status != domain.PaymentPending {
			return types.ErrBillingActionBlocked
		}

		now := timeutil.Now()
		pr.Status = domain.PaymentPaid
		pr.ReviewedByUserID = &req.ReviewerID
		pr.ReviewedAt = &now
		pr.ReviewNotes = req.ReviewNotes
		pr.UpdatedAt = now
		if req.PaymentRef != "" {
			pr.PaymentReference = req.PaymentRef
		}

		if err := txPayments.Update(ctx, pr); err != nil {
			return fmt.Errorf("update payment request: %w", err)
		}

		// Activate/update subscription
		sub, err := txSubs.GetByTenantID(ctx, pr.TenantID)
		if err != nil {
			return fmt.Errorf("get subscription: %w", err)
		}

		maxBranches, maxUsers, features := domain.DefaultSubscription(pr.RequestedTier)
		sub.Tier = pr.RequestedTier
		sub.Status = domain.SubscriptionActive
		sub.MaxBranches = maxBranches
		sub.MaxUsers = maxUsers
		sub.FeaturesJSON = features
		expiresAt := now.Add(SubscriptionDuration)
		sub.ExpiresAt = &expiresAt
		sub.UpdatedAt = now

		if err := txSubs.Update(ctx, sub); err != nil {
			return fmt.Errorf("update subscription: %w", err)
		}

		// Audit within transaction
		auditSvc := NewAuditService(txAudit, s.log)
		auditSvc.Record(ctx, pr.TenantID, req.ReviewerID, "billing.request_paid", "payment_request", pr.ID.String(),
			map[string]any{"tier": pr.RequestedTier, "amount": pr.Amount})
		auditSvc.Record(ctx, pr.TenantID, req.ReviewerID, "subscription.activated", "subscription", sub.ID.String(),
			map[string]any{"tier": sub.Tier, "expires_at": expiresAt})

		result = pr
		return nil
	})

	if err != nil {
		return nil, err
	}

	s.log.Info("payment request marked paid", "id", req.RequestID, "tenant_id", result.TenantID)
	return result, nil
}

type RejectInput struct {
	RequestID   uuid.UUID `json:"-"`
	ReviewerID  uuid.UUID `json:"-"`
	ReviewNotes string    `json:"review_notes"`
}

func (s *BillingService) Reject(ctx context.Context, req RejectInput) (*domain.PaymentRequest, error) {
	pr, err := s.payments.GetByID(ctx, req.RequestID)
	if err != nil {
		return nil, err
	}

	if pr.Status != domain.PaymentPending {
		return nil, types.ErrBillingActionBlocked
	}

	now := timeutil.Now()
	pr.Status = domain.PaymentRejected
	pr.ReviewedByUserID = &req.ReviewerID
	pr.ReviewedAt = &now
	pr.ReviewNotes = req.ReviewNotes
	pr.UpdatedAt = now

	if err := s.payments.Update(ctx, pr); err != nil {
		return nil, fmt.Errorf("update payment request: %w", err)
	}

	s.log.Info("payment request rejected", "id", req.RequestID, "tenant_id", pr.TenantID)
	s.audit.Record(ctx, pr.TenantID, req.ReviewerID, "billing.request_rejected", "payment_request", pr.ID.String(),
		map[string]any{"notes": req.ReviewNotes})

	return pr, nil
}

// DeactivateSubscription sets a tenant's subscription to canceled. Superadmin only.
func (s *BillingService) DeactivateSubscription(ctx context.Context, tenantID, actorID uuid.UUID) error {
	sub, err := s.subscriptions.GetByTenantID(ctx, tenantID)
	if err != nil {
		return err
	}

	sub.Status = domain.SubscriptionCanceled
	sub.UpdatedAt = timeutil.Now()

	if err := s.subscriptions.Update(ctx, sub); err != nil {
		return fmt.Errorf("deactivate subscription: %w", err)
	}

	s.log.Info("subscription deactivated", "tenant_id", tenantID)
	s.audit.Record(ctx, tenantID, actorID, "subscription.deactivated", "subscription", sub.ID.String(), nil)
	return nil
}
