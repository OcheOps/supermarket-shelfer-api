package repository

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/supermarket-shelfer/shelfer-api/internal/domain"
	"github.com/supermarket-shelfer/shelfer-api/internal/platform/db"
	"github.com/supermarket-shelfer/shelfer-api/internal/platform/timeutil"
	"github.com/supermarket-shelfer/shelfer-api/internal/types"
)

type DeviceRepository struct {
	db db.DBTX
}

func NewDeviceRepository(d db.DBTX) *DeviceRepository {
	return &DeviceRepository{db: d}
}

func (r *DeviceRepository) Create(ctx context.Context, device *domain.Device) error {
	query := `INSERT INTO devices (id, tenant_id, branch_id, device_code, app_version, is_active, created_at, updated_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8)`

	_, err := r.db.Exec(ctx, query,
		device.ID, device.TenantID, device.BranchID, device.DeviceCode,
		device.AppVersion, device.IsActive, device.CreatedAt, device.UpdatedAt,
	)
	if err != nil {
		return fmt.Errorf("insert device: %w", err)
	}
	return nil
}

func (r *DeviceRepository) GetByID(ctx context.Context, tenantID, deviceID uuid.UUID) (*domain.Device, error) {
	query := `SELECT id, tenant_id, branch_id, device_code, app_version, last_seen_at, is_active, created_at, updated_at
		FROM devices WHERE id = $1 AND tenant_id = $2`

	return r.scanDevice(r.db.QueryRow(ctx, query, deviceID, tenantID))
}

func (r *DeviceRepository) GetByCode(ctx context.Context, tenantID uuid.UUID, code string) (*domain.Device, error) {
	query := `SELECT id, tenant_id, branch_id, device_code, app_version, last_seen_at, is_active, created_at, updated_at
		FROM devices WHERE device_code = $1 AND tenant_id = $2`

	return r.scanDevice(r.db.QueryRow(ctx, query, code, tenantID))
}

func (r *DeviceRepository) ListByBranch(ctx context.Context, tenantID, branchID uuid.UUID, params types.PaginationParams) ([]domain.Device, int, error) {
	var total int
	if err := r.db.QueryRow(ctx,
		`SELECT COUNT(*) FROM devices WHERE tenant_id = $1 AND branch_id = $2`,
		tenantID, branchID,
	).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("count devices: %w", err)
	}

	query := `SELECT id, tenant_id, branch_id, device_code, app_version, last_seen_at, is_active, created_at, updated_at
		FROM devices WHERE tenant_id = $1 AND branch_id = $2 ORDER BY created_at DESC LIMIT $3 OFFSET $4`

	rows, err := r.db.Query(ctx, query, tenantID, branchID, params.Limit(), params.Offset())
	if err != nil {
		return nil, 0, fmt.Errorf("list devices: %w", err)
	}
	defer rows.Close()

	var devices []domain.Device
	for rows.Next() {
		var d domain.Device
		if err := rows.Scan(&d.ID, &d.TenantID, &d.BranchID, &d.DeviceCode, &d.AppVersion,
			&d.LastSeenAt, &d.IsActive, &d.CreatedAt, &d.UpdatedAt); err != nil {
			return nil, 0, fmt.Errorf("scan device: %w", err)
		}
		devices = append(devices, d)
	}
	return devices, total, nil
}

func (r *DeviceRepository) UpdateHeartbeat(ctx context.Context, deviceID uuid.UUID, seenAt time.Time, appVersion string) error {
	query := `UPDATE devices SET last_seen_at = $1, app_version = $2, updated_at = $3 WHERE id = $4`
	_, err := r.db.Exec(ctx, query, seenAt, appVersion, seenAt, deviceID)
	return err
}

func (r *DeviceRepository) Deactivate(ctx context.Context, tenantID, deviceID uuid.UUID) error {
	query := `UPDATE devices SET is_active = false, updated_at = $1 WHERE id = $2 AND tenant_id = $3`
	result, err := r.db.Exec(ctx, query, timeutil.Now(), deviceID, tenantID)
	if err != nil {
		return fmt.Errorf("deactivate device: %w", err)
	}
	if result.RowsAffected() == 0 {
		return types.ErrNotFound
	}
	return nil
}

func (r *DeviceRepository) scanDevice(row pgx.Row) (*domain.Device, error) {
	var d domain.Device
	err := row.Scan(
		&d.ID, &d.TenantID, &d.BranchID, &d.DeviceCode, &d.AppVersion,
		&d.LastSeenAt, &d.IsActive, &d.CreatedAt, &d.UpdatedAt,
	)
	if err != nil {
		if err == pgx.ErrNoRows {
			return nil, types.ErrNotFound
		}
		return nil, fmt.Errorf("scan device: %w", err)
	}
	return &d, nil
}
