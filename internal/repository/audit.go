package repository

import (
	"context"
	"fmt"

	"github.com/supermarket-shelfer/shelfer-api/internal/domain"
	"github.com/supermarket-shelfer/shelfer-api/internal/platform/db"
)

type AuditRepository struct {
	db db.DBTX
}

func NewAuditRepository(d db.DBTX) *AuditRepository {
	return &AuditRepository{db: d}
}

func (r *AuditRepository) Create(ctx context.Context, log *domain.AuditLog) error {
	query := `INSERT INTO audit_logs (id, tenant_id, actor_user_id, action, entity_type, entity_id, metadata_json, created_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8)`

	_, err := r.db.Exec(ctx, query,
		log.ID, log.TenantID, log.ActorUserID, log.Action,
		log.EntityType, log.EntityID, log.MetadataJSON, log.CreatedAt,
	)
	if err != nil {
		return fmt.Errorf("insert audit log: %w", err)
	}
	return nil
}
