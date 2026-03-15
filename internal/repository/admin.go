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

type AdminRepository struct {
	db db.DBTX
}

func NewAdminRepository(d db.DBTX) *AdminRepository {
	return &AdminRepository{db: d}
}

// --- Overview aggregates ---

type AdminOverviewRow struct {
	TotalTenants         int
	ActiveSubscriptions  int
	InactiveSubscriptions int
	TotalBranches        int
	TotalUsers           int
	TotalDevices         int
	StaleDevices         int
	FailedSyncEvents     int
	PendingPayments      int
}

func (r *AdminRepository) GetOverview(ctx context.Context, staleThreshold time.Duration) (*AdminOverviewRow, error) {
	row := &AdminOverviewRow{}
	staleAt := time.Now().UTC().Add(-staleThreshold)

	err := r.db.QueryRow(ctx, `SELECT COUNT(*) FROM tenants`).Scan(&row.TotalTenants)
	if err != nil {
		return nil, fmt.Errorf("count tenants: %w", err)
	}
	r.db.QueryRow(ctx, `SELECT COUNT(*) FROM subscriptions WHERE status = 'active'`).Scan(&row.ActiveSubscriptions)
	r.db.QueryRow(ctx, `SELECT COUNT(*) FROM subscriptions WHERE status != 'active'`).Scan(&row.InactiveSubscriptions)
	r.db.QueryRow(ctx, `SELECT COUNT(*) FROM branches WHERE is_active = true`).Scan(&row.TotalBranches)
	r.db.QueryRow(ctx, `SELECT COUNT(*) FROM users WHERE is_active = true`).Scan(&row.TotalUsers)
	r.db.QueryRow(ctx, `SELECT COUNT(*) FROM devices WHERE is_active = true`).Scan(&row.TotalDevices)
	r.db.QueryRow(ctx,
		`SELECT COUNT(*) FROM devices WHERE is_active = true AND (last_seen_at IS NULL OR last_seen_at < $1)`,
		staleAt,
	).Scan(&row.StaleDevices)
	r.db.QueryRow(ctx, `SELECT COUNT(*) FROM sync_events WHERE status = 'failed'`).Scan(&row.FailedSyncEvents)
	r.db.QueryRow(ctx, `SELECT COUNT(*) FROM payment_requests WHERE status = 'pending'`).Scan(&row.PendingPayments)

	return row, nil
}

// --- Tenant list with summaries ---

type AdminTenantRow struct {
	ID                 uuid.UUID `json:"id"`
	Name               string    `json:"name"`
	CreatedAt          time.Time `json:"created_at"`
	SubscriptionTier   string    `json:"subscription_tier"`
	SubscriptionStatus string    `json:"subscription_status"`
	BranchCount        int       `json:"branch_count"`
	UserCount          int       `json:"user_count"`
	ActiveDeviceCount  int       `json:"active_device_count"`
	StaleDeviceCount   int       `json:"stale_device_count"`
}

type TenantListFilter struct {
	Search string
	Tier   string
	Status string
}

func (r *AdminRepository) ListTenants(ctx context.Context, filter TenantListFilter, params types.PaginationParams) ([]AdminTenantRow, int, error) {
	staleAt := time.Now().UTC().Add(-domain.DeviceStaleThreshold)

	where := "WHERE 1=1"
	args := []any{}
	argN := 1

	if filter.Search != "" {
		where += fmt.Sprintf(` AND t.name ILIKE $%d`, argN)
		args = append(args, "%"+filter.Search+"%")
		argN++
	}
	if filter.Tier != "" {
		where += fmt.Sprintf(` AND s.tier = $%d`, argN)
		args = append(args, filter.Tier)
		argN++
	}
	if filter.Status != "" {
		where += fmt.Sprintf(` AND s.status = $%d`, argN)
		args = append(args, filter.Status)
		argN++
	}

	// Count
	var total int
	countQ := fmt.Sprintf(`SELECT COUNT(*) FROM tenants t LEFT JOIN subscriptions s ON s.tenant_id = t.id %s`, where)
	if err := r.db.QueryRow(ctx, countQ, args...).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("count admin tenants: %w", err)
	}

	// List
	listQ := fmt.Sprintf(`
		SELECT
			t.id, t.name, t.created_at,
			COALESCE(s.tier, 'none') AS tier,
			COALESCE(s.status, 'none') AS status,
			(SELECT COUNT(*) FROM branches b WHERE b.tenant_id = t.id AND b.is_active = true),
			(SELECT COUNT(*) FROM users u WHERE u.tenant_id = t.id AND u.is_active = true),
			(SELECT COUNT(*) FROM devices d WHERE d.tenant_id = t.id AND d.is_active = true AND d.last_seen_at >= $%d),
			(SELECT COUNT(*) FROM devices d WHERE d.tenant_id = t.id AND d.is_active = true AND (d.last_seen_at IS NULL OR d.last_seen_at < $%d))
		FROM tenants t
		LEFT JOIN subscriptions s ON s.tenant_id = t.id
		%s
		ORDER BY t.created_at DESC
		LIMIT $%d OFFSET $%d
	`, argN, argN, where, argN+1, argN+2)

	listArgs := append(args, staleAt, params.Limit(), params.Offset())

	rows, err := r.db.Query(ctx, listQ, listArgs...)
	if err != nil {
		return nil, 0, fmt.Errorf("list admin tenants: %w", err)
	}
	defer rows.Close()

	var results []AdminTenantRow
	for rows.Next() {
		var t AdminTenantRow
		if err := rows.Scan(
			&t.ID, &t.Name, &t.CreatedAt,
			&t.SubscriptionTier, &t.SubscriptionStatus,
			&t.BranchCount, &t.UserCount,
			&t.ActiveDeviceCount, &t.StaleDeviceCount,
		); err != nil {
			return nil, 0, fmt.Errorf("scan admin tenant: %w", err)
		}
		results = append(results, t)
	}

	return results, total, nil
}

// --- Tenant detail ---

type AdminTenantDetail struct {
	ID                 uuid.UUID  `json:"id"`
	Name               string     `json:"name"`
	CreatedAt          time.Time  `json:"created_at"`
	SubscriptionTier   string     `json:"subscription_tier"`
	SubscriptionStatus string     `json:"subscription_status"`
	ExpiresAt          *time.Time `json:"expires_at"`
	MaxBranches        int        `json:"max_branches"`
	MaxUsers           int        `json:"max_users"`
	BranchCount        int        `json:"branch_count"`
	UserCount          int        `json:"user_count"`
	ProductCount       int        `json:"product_count"`
	DeviceCount        int        `json:"device_count"`
	StaleDeviceCount   int        `json:"stale_device_count"`
	FailedSyncCount    int        `json:"failed_sync_count"`
	LastSyncAt         *time.Time `json:"last_sync_at"`
	PendingPayments    int        `json:"pending_payments"`
}

func (r *AdminRepository) GetTenantDetail(ctx context.Context, tenantID uuid.UUID) (*AdminTenantDetail, error) {
	staleAt := time.Now().UTC().Add(-domain.DeviceStaleThreshold)

	d := &AdminTenantDetail{}
	err := r.db.QueryRow(ctx, `
		SELECT t.id, t.name, t.created_at,
			COALESCE(s.tier, 'none'), COALESCE(s.status, 'none'),
			s.expires_at, COALESCE(s.max_branches, 0), COALESCE(s.max_users, 0)
		FROM tenants t LEFT JOIN subscriptions s ON s.tenant_id = t.id
		WHERE t.id = $1
	`, tenantID).Scan(
		&d.ID, &d.Name, &d.CreatedAt,
		&d.SubscriptionTier, &d.SubscriptionStatus,
		&d.ExpiresAt, &d.MaxBranches, &d.MaxUsers,
	)
	if err != nil {
		if err == pgx.ErrNoRows {
			return nil, types.ErrNotFound
		}
		return nil, fmt.Errorf("get tenant detail: %w", err)
	}

	r.db.QueryRow(ctx, `SELECT COUNT(*) FROM branches WHERE tenant_id = $1 AND is_active = true`, tenantID).Scan(&d.BranchCount)
	r.db.QueryRow(ctx, `SELECT COUNT(*) FROM users WHERE tenant_id = $1 AND is_active = true`, tenantID).Scan(&d.UserCount)
	r.db.QueryRow(ctx, `SELECT COUNT(*) FROM products WHERE tenant_id = $1 AND is_active = true`, tenantID).Scan(&d.ProductCount)
	r.db.QueryRow(ctx, `SELECT COUNT(*) FROM devices WHERE tenant_id = $1 AND is_active = true`, tenantID).Scan(&d.DeviceCount)
	r.db.QueryRow(ctx,
		`SELECT COUNT(*) FROM devices WHERE tenant_id = $1 AND is_active = true AND (last_seen_at IS NULL OR last_seen_at < $2)`,
		tenantID, staleAt,
	).Scan(&d.StaleDeviceCount)
	r.db.QueryRow(ctx, `SELECT COUNT(*) FROM sync_events WHERE tenant_id = $1 AND status = 'failed'`, tenantID).Scan(&d.FailedSyncCount)
	r.db.QueryRow(ctx, `SELECT MAX(received_at) FROM sync_events WHERE tenant_id = $1`, tenantID).Scan(&d.LastSyncAt)
	r.db.QueryRow(ctx, `SELECT COUNT(*) FROM payment_requests WHERE tenant_id = $1 AND status = 'pending'`, tenantID).Scan(&d.PendingPayments)

	return d, nil
}

// --- Devices cross-tenant ---

type AdminDeviceRow struct {
	ID         uuid.UUID    `json:"id"`
	TenantID   uuid.UUID    `json:"tenant_id"`
	TenantName string       `json:"tenant_name"`
	BranchID   uuid.UUID    `json:"branch_id"`
	BranchName string       `json:"branch_name"`
	DeviceCode string       `json:"device_code"`
	AppVersion string       `json:"app_version"`
	IsActive   bool         `json:"is_active"`
	LastSeenAt *time.Time   `json:"last_seen_at"`
	Health     domain.DeviceHealth `json:"health"`
}

type AdminDeviceFilter struct {
	TenantID string
	IsActive *bool
}

func (r *AdminRepository) ListDevices(ctx context.Context, filter AdminDeviceFilter, params types.PaginationParams) ([]AdminDeviceRow, int, error) {
	where := "WHERE 1=1"
	args := []any{}
	argN := 1

	if filter.TenantID != "" {
		where += fmt.Sprintf(` AND d.tenant_id = $%d`, argN)
		args = append(args, filter.TenantID)
		argN++
	}
	if filter.IsActive != nil {
		where += fmt.Sprintf(` AND d.is_active = $%d`, argN)
		args = append(args, *filter.IsActive)
		argN++
	}

	var total int
	countQ := fmt.Sprintf(`SELECT COUNT(*) FROM devices d %s`, where)
	if err := r.db.QueryRow(ctx, countQ, args...).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("count admin devices: %w", err)
	}

	listQ := fmt.Sprintf(`
		SELECT d.id, d.tenant_id, t.name, d.branch_id, b.name,
			d.device_code, d.app_version, d.is_active, d.last_seen_at
		FROM devices d
		JOIN tenants t ON t.id = d.tenant_id
		JOIN branches b ON b.id = d.branch_id
		%s
		ORDER BY d.last_seen_at DESC NULLS LAST
		LIMIT $%d OFFSET $%d
	`, where, argN, argN+1)

	listArgs := append(args, params.Limit(), params.Offset())
	rows, err := r.db.Query(ctx, listQ, listArgs...)
	if err != nil {
		return nil, 0, fmt.Errorf("list admin devices: %w", err)
	}
	defer rows.Close()

	var results []AdminDeviceRow
	for rows.Next() {
		var d AdminDeviceRow
		if err := rows.Scan(
			&d.ID, &d.TenantID, &d.TenantName, &d.BranchID, &d.BranchName,
			&d.DeviceCode, &d.AppVersion, &d.IsActive, &d.LastSeenAt,
		); err != nil {
			return nil, 0, fmt.Errorf("scan admin device: %w", err)
		}
		d.Health = domain.DeriveDeviceHealth(d.LastSeenAt)
		results = append(results, d)
	}

	return results, total, nil
}

// --- Sync events cross-tenant ---

type AdminSyncEventRow struct {
	ID           uuid.UUID  `json:"id"`
	TenantID     uuid.UUID  `json:"tenant_id"`
	TenantName   string     `json:"tenant_name"`
	BranchID     uuid.UUID  `json:"branch_id"`
	BranchName   string     `json:"branch_name"`
	DeviceID     uuid.UUID  `json:"device_id"`
	DeviceCode   string     `json:"device_code"`
	EventID      string     `json:"event_id"`
	EventType    string     `json:"event_type"`
	Status       string     `json:"status"`
	ErrorMessage string     `json:"error_message"`
	ReceivedAt   time.Time  `json:"received_at"`
	ProcessedAt  *time.Time `json:"processed_at"`
}

type AdminSyncFilter struct {
	TenantID  string
	Status    string
	EventType string
}

func (r *AdminRepository) ListSyncEvents(ctx context.Context, filter AdminSyncFilter, params types.PaginationParams) ([]AdminSyncEventRow, int, error) {
	where := "WHERE 1=1"
	args := []any{}
	argN := 1

	if filter.Status != "" {
		where += fmt.Sprintf(` AND se.status = $%d`, argN)
		args = append(args, filter.Status)
		argN++
	} else {
		// Default to failed only
		where += fmt.Sprintf(` AND se.status = $%d`, argN)
		args = append(args, "failed")
		argN++
	}
	if filter.TenantID != "" {
		where += fmt.Sprintf(` AND se.tenant_id = $%d`, argN)
		args = append(args, filter.TenantID)
		argN++
	}
	if filter.EventType != "" {
		where += fmt.Sprintf(` AND se.event_type = $%d`, argN)
		args = append(args, filter.EventType)
		argN++
	}

	var total int
	countQ := fmt.Sprintf(`SELECT COUNT(*) FROM sync_events se %s`, where)
	if err := r.db.QueryRow(ctx, countQ, args...).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("count admin sync events: %w", err)
	}

	listQ := fmt.Sprintf(`
		SELECT se.id, se.tenant_id, t.name, se.branch_id, b.name,
			se.device_id, d.device_code,
			se.event_id, se.event_type, se.status, se.error_message,
			se.received_at, se.processed_at
		FROM sync_events se
		JOIN tenants t ON t.id = se.tenant_id
		JOIN branches b ON b.id = se.branch_id
		JOIN devices d ON d.id = se.device_id
		%s
		ORDER BY se.received_at DESC
		LIMIT $%d OFFSET $%d
	`, where, argN, argN+1)

	listArgs := append(args, params.Limit(), params.Offset())
	rows, err := r.db.Query(ctx, listQ, listArgs...)
	if err != nil {
		return nil, 0, fmt.Errorf("list admin sync events: %w", err)
	}
	defer rows.Close()

	var results []AdminSyncEventRow
	for rows.Next() {
		var e AdminSyncEventRow
		if err := rows.Scan(
			&e.ID, &e.TenantID, &e.TenantName, &e.BranchID, &e.BranchName,
			&e.DeviceID, &e.DeviceCode,
			&e.EventID, &e.EventType, &e.Status, &e.ErrorMessage,
			&e.ReceivedAt, &e.ProcessedAt,
		); err != nil {
			return nil, 0, fmt.Errorf("scan admin sync event: %w", err)
		}
		results = append(results, e)
	}

	return results, total, nil
}
