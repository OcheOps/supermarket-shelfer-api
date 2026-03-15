package repository

import (
	"context"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/supermarket-shelfer/shelfer-api/internal/domain"
	"github.com/supermarket-shelfer/shelfer-api/internal/platform/db"
	"github.com/supermarket-shelfer/shelfer-api/internal/platform/timeutil"
	"github.com/supermarket-shelfer/shelfer-api/internal/types"
)

type BranchRepository struct {
	db db.DBTX
}

func NewBranchRepository(d db.DBTX) *BranchRepository {
	return &BranchRepository{db: d}
}

func (r *BranchRepository) Create(ctx context.Context, branch *domain.Branch) error {
	query := `INSERT INTO branches (id, tenant_id, name, code, address, is_active, created_at, updated_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8)`

	_, err := r.db.Exec(ctx, query,
		branch.ID, branch.TenantID, branch.Name, branch.Code,
		branch.Address, branch.IsActive, branch.CreatedAt, branch.UpdatedAt,
	)
	if err != nil {
		return fmt.Errorf("insert branch: %w", err)
	}
	return nil
}

func (r *BranchRepository) GetByID(ctx context.Context, tenantID, branchID uuid.UUID) (*domain.Branch, error) {
	query := `SELECT id, tenant_id, name, code, address, is_active, created_at, updated_at
		FROM branches WHERE id = $1 AND tenant_id = $2`

	var b domain.Branch
	err := r.db.QueryRow(ctx, query, branchID, tenantID).Scan(
		&b.ID, &b.TenantID, &b.Name, &b.Code, &b.Address,
		&b.IsActive, &b.CreatedAt, &b.UpdatedAt,
	)
	if err != nil {
		if err == pgx.ErrNoRows {
			return nil, types.ErrNotFound
		}
		return nil, fmt.Errorf("get branch: %w", err)
	}
	return &b, nil
}

func (r *BranchRepository) ListByTenant(ctx context.Context, tenantID uuid.UUID, activeOnly bool, params types.PaginationParams) ([]domain.Branch, int, error) {
	filter := `WHERE tenant_id = $1`
	if activeOnly {
		filter += ` AND is_active = true`
	}

	var total int
	if err := r.db.QueryRow(ctx, `SELECT COUNT(*) FROM branches `+filter, tenantID).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("count branches: %w", err)
	}

	query := `SELECT id, tenant_id, name, code, address, is_active, created_at, updated_at
		FROM branches ` + filter + ` ORDER BY created_at DESC LIMIT $2 OFFSET $3`

	rows, err := r.db.Query(ctx, query, tenantID, params.Limit(), params.Offset())
	if err != nil {
		return nil, 0, fmt.Errorf("list branches: %w", err)
	}
	defer rows.Close()

	var branches []domain.Branch
	for rows.Next() {
		var b domain.Branch
		if err := rows.Scan(&b.ID, &b.TenantID, &b.Name, &b.Code, &b.Address,
			&b.IsActive, &b.CreatedAt, &b.UpdatedAt); err != nil {
			return nil, 0, fmt.Errorf("scan branch: %w", err)
		}
		branches = append(branches, b)
	}

	return branches, total, nil
}

func (r *BranchRepository) CountByTenant(ctx context.Context, tenantID uuid.UUID) (int, error) {
	var count int
	err := r.db.QueryRow(ctx, `SELECT COUNT(*) FROM branches WHERE tenant_id = $1 AND is_active = true`, tenantID).Scan(&count)
	return count, err
}

func (r *BranchRepository) Deactivate(ctx context.Context, tenantID, branchID uuid.UUID) error {
	query := `UPDATE branches SET is_active = false, updated_at = $1 WHERE id = $2 AND tenant_id = $3`
	result, err := r.db.Exec(ctx, query, timeutil.Now(), branchID, tenantID)
	if err != nil {
		return fmt.Errorf("deactivate branch: %w", err)
	}
	if result.RowsAffected() == 0 {
		return types.ErrNotFound
	}
	return nil
}
