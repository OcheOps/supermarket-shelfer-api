package repository

import (
	"context"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/supermarket-shelfer/shelfer-api/internal/domain"
	"github.com/supermarket-shelfer/shelfer-api/internal/platform/db"
	"github.com/supermarket-shelfer/shelfer-api/internal/types"
)

type PaymentRequestRepository struct {
	db db.DBTX
}

func NewPaymentRequestRepository(d db.DBTX) *PaymentRequestRepository {
	return &PaymentRequestRepository{db: d}
}

func (r *PaymentRequestRepository) Create(ctx context.Context, pr *domain.PaymentRequest) error {
	query := `INSERT INTO payment_requests
		(id, tenant_id, subscription_id, requested_tier, request_type, status, amount, currency,
		 payment_method, payment_reference, notes, requested_by_user_id, created_at, updated_at)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14)`

	_, err := r.db.Exec(ctx, query,
		pr.ID, pr.TenantID, pr.SubscriptionID, pr.RequestedTier, pr.RequestType,
		pr.Status, pr.Amount, pr.Currency, pr.PaymentMethod, pr.PaymentReference,
		pr.Notes, pr.RequestedByUserID, pr.CreatedAt, pr.UpdatedAt,
	)
	if err != nil {
		return fmt.Errorf("insert payment request: %w", err)
	}
	return nil
}

func (r *PaymentRequestRepository) GetByID(ctx context.Context, id uuid.UUID) (*domain.PaymentRequest, error) {
	query := `SELECT id, tenant_id, subscription_id, requested_tier, request_type, status, amount, currency,
		payment_method, payment_reference, notes, requested_by_user_id, reviewed_by_user_id, review_notes,
		created_at, reviewed_at, updated_at
		FROM payment_requests WHERE id = $1`

	return r.scanOne(r.db.QueryRow(ctx, query, id))
}

func (r *PaymentRequestRepository) GetByIDForTenant(ctx context.Context, tenantID, id uuid.UUID) (*domain.PaymentRequest, error) {
	query := `SELECT id, tenant_id, subscription_id, requested_tier, request_type, status, amount, currency,
		payment_method, payment_reference, notes, requested_by_user_id, reviewed_by_user_id, review_notes,
		created_at, reviewed_at, updated_at
		FROM payment_requests WHERE id = $1 AND tenant_id = $2`

	return r.scanOne(r.db.QueryRow(ctx, query, id, tenantID))
}

// HasPendingByType checks if a tenant already has a pending request of the given type.
func (r *PaymentRequestRepository) HasPendingByType(ctx context.Context, tenantID uuid.UUID, reqType domain.PaymentRequestType) (bool, error) {
	var exists bool
	err := r.db.QueryRow(ctx,
		`SELECT EXISTS(SELECT 1 FROM payment_requests WHERE tenant_id = $1 AND request_type = $2 AND status = 'pending')`,
		tenantID, reqType,
	).Scan(&exists)
	return exists, err
}

func (r *PaymentRequestRepository) ListByTenant(ctx context.Context, tenantID uuid.UUID, params types.PaginationParams) ([]domain.PaymentRequest, int, error) {
	var total int
	if err := r.db.QueryRow(ctx,
		`SELECT COUNT(*) FROM payment_requests WHERE tenant_id = $1`, tenantID,
	).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("count payment requests: %w", err)
	}

	query := `SELECT id, tenant_id, subscription_id, requested_tier, request_type, status, amount, currency,
		payment_method, payment_reference, notes, requested_by_user_id, reviewed_by_user_id, review_notes,
		created_at, reviewed_at, updated_at
		FROM payment_requests WHERE tenant_id = $1 ORDER BY created_at DESC LIMIT $2 OFFSET $3`

	return r.scanMany(ctx, query, total, tenantID, params.Limit(), params.Offset())
}

// ListAll returns all payment requests with optional status filter. For superadmin.
func (r *PaymentRequestRepository) ListAll(ctx context.Context, statusFilter string, params types.PaginationParams) ([]domain.PaymentRequest, int, error) {
	var total int
	countQ := `SELECT COUNT(*) FROM payment_requests`
	listQ := `SELECT id, tenant_id, subscription_id, requested_tier, request_type, status, amount, currency,
		payment_method, payment_reference, notes, requested_by_user_id, reviewed_by_user_id, review_notes,
		created_at, reviewed_at, updated_at
		FROM payment_requests`

	if statusFilter != "" {
		countQ += ` WHERE status = $1`
		if err := r.db.QueryRow(ctx, countQ, statusFilter).Scan(&total); err != nil {
			return nil, 0, fmt.Errorf("count: %w", err)
		}
		listQ += ` WHERE status = $1 ORDER BY created_at DESC LIMIT $2 OFFSET $3`
		return r.scanMany(ctx, listQ, total, statusFilter, params.Limit(), params.Offset())
	}

	if err := r.db.QueryRow(ctx, countQ).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("count: %w", err)
	}
	listQ += ` ORDER BY created_at DESC LIMIT $1 OFFSET $2`
	return r.scanMany(ctx, listQ, total, params.Limit(), params.Offset())
}

func (r *PaymentRequestRepository) Update(ctx context.Context, pr *domain.PaymentRequest) error {
	query := `UPDATE payment_requests SET status = $1, payment_reference = $2, reviewed_by_user_id = $3,
		review_notes = $4, reviewed_at = $5, updated_at = $6
		WHERE id = $7`

	result, err := r.db.Exec(ctx, query,
		pr.Status, pr.PaymentReference, pr.ReviewedByUserID,
		pr.ReviewNotes, pr.ReviewedAt, pr.UpdatedAt, pr.ID,
	)
	if err != nil {
		return fmt.Errorf("update payment request: %w", err)
	}
	if result.RowsAffected() == 0 {
		return types.ErrNotFound
	}
	return nil
}

func (r *PaymentRequestRepository) scanOne(row pgx.Row) (*domain.PaymentRequest, error) {
	var pr domain.PaymentRequest
	err := row.Scan(
		&pr.ID, &pr.TenantID, &pr.SubscriptionID, &pr.RequestedTier, &pr.RequestType,
		&pr.Status, &pr.Amount, &pr.Currency, &pr.PaymentMethod, &pr.PaymentReference,
		&pr.Notes, &pr.RequestedByUserID, &pr.ReviewedByUserID, &pr.ReviewNotes,
		&pr.CreatedAt, &pr.ReviewedAt, &pr.UpdatedAt,
	)
	if err != nil {
		if err == pgx.ErrNoRows {
			return nil, types.ErrNotFound
		}
		return nil, fmt.Errorf("scan payment request: %w", err)
	}
	return &pr, nil
}

func (r *PaymentRequestRepository) scanMany(ctx context.Context, query string, total int, args ...any) ([]domain.PaymentRequest, int, error) {
	rows, err := r.db.Query(ctx, query, args...)
	if err != nil {
		return nil, 0, fmt.Errorf("list payment requests: %w", err)
	}
	defer rows.Close()

	var results []domain.PaymentRequest
	for rows.Next() {
		var pr domain.PaymentRequest
		if err := rows.Scan(
			&pr.ID, &pr.TenantID, &pr.SubscriptionID, &pr.RequestedTier, &pr.RequestType,
			&pr.Status, &pr.Amount, &pr.Currency, &pr.PaymentMethod, &pr.PaymentReference,
			&pr.Notes, &pr.RequestedByUserID, &pr.ReviewedByUserID, &pr.ReviewNotes,
			&pr.CreatedAt, &pr.ReviewedAt, &pr.UpdatedAt,
		); err != nil {
			return nil, 0, fmt.Errorf("scan payment request row: %w", err)
		}
		results = append(results, pr)
	}
	return results, total, nil
}
