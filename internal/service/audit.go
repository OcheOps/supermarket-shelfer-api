package service

import (
	"context"
	"encoding/json"
	"log/slog"

	"github.com/google/uuid"
	"github.com/supermarket-shelfer/shelfer-api/internal/domain"
	"github.com/supermarket-shelfer/shelfer-api/internal/platform/id"
	"github.com/supermarket-shelfer/shelfer-api/internal/platform/timeutil"
	"github.com/supermarket-shelfer/shelfer-api/internal/repository"
)

type AuditService struct {
	audits *repository.AuditRepository
	log    *slog.Logger
}

func NewAuditService(audits *repository.AuditRepository, log *slog.Logger) *AuditService {
	return &AuditService{audits: audits, log: log}
}

// Record writes an audit log entry. Errors are logged but not propagated
// to avoid failing business operations due to audit logging issues.
func (s *AuditService) Record(ctx context.Context, tenantID, actorUserID uuid.UUID, action, entityType, entityID string, metadata any) {
	metaJSON, err := json.Marshal(metadata)
	if err != nil {
		metaJSON = []byte("{}")
	}

	entry := &domain.AuditLog{
		ID:           id.New(),
		TenantID:     tenantID,
		ActorUserID:  actorUserID,
		Action:       action,
		EntityType:   entityType,
		EntityID:     entityID,
		MetadataJSON: metaJSON,
		CreatedAt:    timeutil.Now(),
	}

	if err := s.audits.Create(ctx, entry); err != nil {
		s.log.Error("failed to write audit log",
			"action", action,
			"entity_type", entityType,
			"entity_id", entityID,
			"error", err,
		)
	}
}
