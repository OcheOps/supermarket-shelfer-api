package repository

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/supermarket-shelfer/shelfer-api/internal/domain"
	"github.com/supermarket-shelfer/shelfer-api/internal/platform/db"
	"github.com/supermarket-shelfer/shelfer-api/internal/types"
)

type SyncEventRepository struct {
	db db.DBTX
}

func NewSyncEventRepository(d db.DBTX) *SyncEventRepository {
	return &SyncEventRepository{db: d}
}

func (r *SyncEventRepository) Create(ctx context.Context, event *domain.SyncEvent) error {
	query := `INSERT INTO sync_events (id, tenant_id, branch_id, device_id, event_id, event_type, aggregate_type, aggregate_id, payload_json, received_at, status)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11)`

	_, err := r.db.Exec(ctx, query,
		event.ID, event.TenantID, event.BranchID, event.DeviceID,
		event.EventID, event.EventType, event.AggregateType, event.AggregateID,
		event.PayloadJSON, event.ReceivedAt, event.Status,
	)
	if err != nil {
		return fmt.Errorf("insert sync event: %w", err)
	}
	return nil
}

// GetStatusByEventID returns the status of an existing event, or empty string if not found.
func (r *SyncEventRepository) GetStatusByEventID(ctx context.Context, tenantID, deviceID uuid.UUID, eventID string) (domain.SyncEventStatus, error) {
	query := `SELECT status FROM sync_events WHERE tenant_id = $1 AND device_id = $2 AND event_id = $3`
	var status domain.SyncEventStatus
	err := r.db.QueryRow(ctx, query, tenantID, deviceID, eventID).Scan(&status)
	if err != nil {
		if err == pgx.ErrNoRows {
			return "", nil
		}
		return "", fmt.Errorf("get sync event status: %w", err)
	}
	return status, nil
}

func (r *SyncEventRepository) MarkProcessed(ctx context.Context, id uuid.UUID, processedAt time.Time) error {
	query := `UPDATE sync_events SET status = 'processed', processed_at = $1 WHERE id = $2`
	_, err := r.db.Exec(ctx, query, processedAt, id)
	return err
}

func (r *SyncEventRepository) MarkFailed(ctx context.Context, id uuid.UUID, errMsg string) error {
	query := `UPDATE sync_events SET status = 'failed', error_message = $1, processed_at = $2 WHERE id = $3`
	_, err := r.db.Exec(ctx, query, errMsg, time.Now().UTC(), id)
	return err
}

func (r *SyncEventRepository) GetByID(ctx context.Context, id uuid.UUID) (*domain.SyncEvent, error) {
	query := `SELECT id, tenant_id, branch_id, device_id, event_id, event_type, aggregate_type, aggregate_id,
		payload_json, received_at, processed_at, status, error_message
		FROM sync_events WHERE id = $1`

	var e domain.SyncEvent
	err := r.db.QueryRow(ctx, query, id).Scan(
		&e.ID, &e.TenantID, &e.BranchID, &e.DeviceID, &e.EventID,
		&e.EventType, &e.AggregateType, &e.AggregateID, &e.PayloadJSON,
		&e.ReceivedAt, &e.ProcessedAt, &e.Status, &e.ErrorMessage,
	)
	if err != nil {
		if err == pgx.ErrNoRows {
			return nil, types.ErrNotFound
		}
		return nil, fmt.Errorf("get sync event: %w", err)
	}
	return &e, nil
}
