package repository

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/supermarket-shelfer/shelfer-api/internal/platform/db"
	"github.com/supermarket-shelfer/shelfer-api/internal/platform/id"
	"github.com/supermarket-shelfer/shelfer-api/internal/platform/timeutil"
	"github.com/supermarket-shelfer/shelfer-api/internal/types"
)

type ActivityLog struct {
	ID        string    `json:"id"`
	UserName  string    `json:"user_name"`
	UserRole  string    `json:"user_role"`
	Action    string    `json:"action"`
	Details   string    `json:"details"`
	CreatedAt time.Time `json:"created_at"`
}

type ActivityRepository struct {
	db db.DBTX
}

func NewActivityRepository(d db.DBTX) *ActivityRepository {
	return &ActivityRepository{db: d}
}

func (r *ActivityRepository) Log(ctx context.Context, tenantID, userID uuid.UUID, userName, userRole, action, details string) {
	r.db.Exec(ctx,
		`INSERT INTO activity_logs (id, tenant_id, user_id, user_name, user_role, action, details, created_at) VALUES ($1,$2,$3,$4,$5,$6,$7,$8)`,
		id.New(), tenantID, userID, userName, userRole, action, details, timeutil.Now(),
	)
}

func (r *ActivityRepository) ListByTenant(ctx context.Context, tenantID uuid.UUID, params types.PaginationParams) ([]ActivityLog, int, error) {
	var total int
	r.db.QueryRow(ctx, `SELECT COUNT(*) FROM activity_logs WHERE tenant_id = $1`, tenantID).Scan(&total)

	rows, err := r.db.Query(ctx,
		`SELECT id, user_name, user_role, action, details, created_at FROM activity_logs WHERE tenant_id = $1 ORDER BY created_at DESC LIMIT $2 OFFSET $3`,
		tenantID, params.Limit(), params.Offset(),
	)
	if err != nil {
		return nil, 0, fmt.Errorf("list activity: %w", err)
	}
	defer rows.Close()

	var logs []ActivityLog
	for rows.Next() {
		var l ActivityLog
		rows.Scan(&l.ID, &l.UserName, &l.UserRole, &l.Action, &l.Details, &l.CreatedAt)
		logs = append(logs, l)
	}
	if logs == nil { logs = []ActivityLog{} }
	return logs, total, nil
}
