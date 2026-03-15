package repository

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/supermarket-shelfer/shelfer-api/internal/domain"
	"github.com/supermarket-shelfer/shelfer-api/internal/platform/db"
	"github.com/supermarket-shelfer/shelfer-api/internal/types"
)

type SubscriptionRepository struct {
	db db.DBTX
}

func NewSubscriptionRepository(d db.DBTX) *SubscriptionRepository {
	return &SubscriptionRepository{db: d}
}

func (r *SubscriptionRepository) Create(ctx context.Context, sub *domain.Subscription) error {
	featJSON, err := json.Marshal(sub.FeaturesJSON)
	if err != nil {
		return fmt.Errorf("marshal features: %w", err)
	}

	query := `INSERT INTO subscriptions (id, tenant_id, tier, status, expires_at, max_branches, max_users, features_json, created_at, updated_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)`

	_, err = r.db.Exec(ctx, query,
		sub.ID, sub.TenantID, sub.Tier, sub.Status, sub.ExpiresAt,
		sub.MaxBranches, sub.MaxUsers, featJSON, sub.CreatedAt, sub.UpdatedAt,
	)
	if err != nil {
		return fmt.Errorf("insert subscription: %w", err)
	}
	return nil
}

func (r *SubscriptionRepository) GetByTenantID(ctx context.Context, tenantID uuid.UUID) (*domain.Subscription, error) {
	query := `SELECT id, tenant_id, tier, status, expires_at, max_branches, max_users, features_json, created_at, updated_at
		FROM subscriptions WHERE tenant_id = $1`

	var sub domain.Subscription
	var featJSON []byte
	err := r.db.QueryRow(ctx, query, tenantID).Scan(
		&sub.ID, &sub.TenantID, &sub.Tier, &sub.Status, &sub.ExpiresAt,
		&sub.MaxBranches, &sub.MaxUsers, &featJSON, &sub.CreatedAt, &sub.UpdatedAt,
	)
	if err != nil {
		if err == pgx.ErrNoRows {
			return nil, types.ErrNotFound
		}
		return nil, fmt.Errorf("get subscription: %w", err)
	}

	if err := json.Unmarshal(featJSON, &sub.FeaturesJSON); err != nil {
		return nil, fmt.Errorf("unmarshal features: %w", err)
	}

	return &sub, nil
}

func (r *SubscriptionRepository) Update(ctx context.Context, sub *domain.Subscription) error {
	featJSON, err := json.Marshal(sub.FeaturesJSON)
	if err != nil {
		return fmt.Errorf("marshal features: %w", err)
	}

	query := `UPDATE subscriptions SET tier = $1, status = $2, expires_at = $3,
		max_branches = $4, max_users = $5, features_json = $6, updated_at = $7
		WHERE id = $8 AND tenant_id = $9`

	result, err := r.db.Exec(ctx, query,
		sub.Tier, sub.Status, sub.ExpiresAt,
		sub.MaxBranches, sub.MaxUsers, featJSON, sub.UpdatedAt,
		sub.ID, sub.TenantID,
	)
	if err != nil {
		return fmt.Errorf("update subscription: %w", err)
	}
	if result.RowsAffected() == 0 {
		return types.ErrNotFound
	}
	return nil
}
