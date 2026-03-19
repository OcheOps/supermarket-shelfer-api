package repository

import (
	"context"
	"fmt"

	"github.com/google/uuid"
	"github.com/supermarket-shelfer/shelfer-api/internal/domain"
	"github.com/supermarket-shelfer/shelfer-api/internal/platform/db"
	"github.com/supermarket-shelfer/shelfer-api/internal/platform/timeutil"
	"github.com/supermarket-shelfer/shelfer-api/internal/types"
)

type InventoryRepository struct {
	db db.DBTX
}

func NewInventoryRepository(d db.DBTX) *InventoryRepository {
	return &InventoryRepository{db: d}
}

func (r *InventoryRepository) ListByBranch(ctx context.Context, tenantID, branchID uuid.UUID, params types.PaginationParams) ([]domain.BranchInventory, int, error) {
	var total int
	if err := r.db.QueryRow(ctx,
		`SELECT COUNT(*) FROM branch_inventory WHERE tenant_id = $1 AND branch_id = $2`,
		tenantID, branchID,
	).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("count inventory: %w", err)
	}

	query := `SELECT bi.id, bi.tenant_id, bi.branch_id, bi.product_id,
			COALESCE(p.name, ''), COALESCE(p.sku, ''),
			bi.quantity_on_hand, COALESCE(p.reorder_level, 0), bi.updated_at
		FROM branch_inventory bi
		LEFT JOIN products p ON p.id = bi.product_id
		WHERE bi.tenant_id = $1 AND bi.branch_id = $2
		ORDER BY p.name ASC LIMIT $3 OFFSET $4`

	rows, err := r.db.Query(ctx, query, tenantID, branchID, params.Limit(), params.Offset())
	if err != nil {
		return nil, 0, fmt.Errorf("list inventory: %w", err)
	}
	defer rows.Close()

	var items []domain.BranchInventory
	for rows.Next() {
		var inv domain.BranchInventory
		if err := rows.Scan(&inv.ID, &inv.TenantID, &inv.BranchID, &inv.ProductID,
			&inv.ProductName, &inv.ProductSKU,
			&inv.QuantityOnHand, &inv.ReorderLevel, &inv.UpdatedAt); err != nil {
			return nil, 0, fmt.Errorf("scan inventory: %w", err)
		}
		items = append(items, inv)
	}
	return items, total, nil
}

// UpsertQuantityLocked performs a locked upsert of inventory quantity.
// Uses INSERT ... ON CONFLICT ... DO UPDATE which acquires a row-level lock
// on the conflicting row, ensuring serialized access within a transaction.
func (r *InventoryRepository) UpsertQuantityLocked(ctx context.Context, tenantID, branchID, productID uuid.UUID, delta int) (int, error) {
	query := `INSERT INTO branch_inventory (id, tenant_id, branch_id, product_id, quantity_on_hand, updated_at)
		VALUES (uuid_generate_v4(), $1, $2, $3, $4, $5)
		ON CONFLICT (branch_id, product_id)
		DO UPDATE SET quantity_on_hand = branch_inventory.quantity_on_hand + EXCLUDED.quantity_on_hand, updated_at = $5
		RETURNING quantity_on_hand`

	var newQty int
	err := r.db.QueryRow(ctx, query, tenantID, branchID, productID, delta, timeutil.Now()).Scan(&newQty)
	if err != nil {
		return 0, fmt.Errorf("upsert inventory: %w", err)
	}
	return newQty, nil
}

// LockAndGetQuantity acquires a FOR UPDATE lock on an inventory row.
// Returns ErrNotFound if no row exists for this branch/product.
func (r *InventoryRepository) LockAndGetQuantity(ctx context.Context, branchID, productID uuid.UUID) (int, error) {
	query := `SELECT quantity_on_hand FROM branch_inventory WHERE branch_id = $1 AND product_id = $2 FOR UPDATE`
	var qty int
	err := r.db.QueryRow(ctx, query, branchID, productID).Scan(&qty)
	if err != nil {
		return 0, err
	}
	return qty, nil
}

func (r *InventoryRepository) CreateMovement(ctx context.Context, m *domain.InventoryMovement) error {
	query := `INSERT INTO inventory_movements (id, tenant_id, branch_id, product_id, movement_type, quantity_delta, reference_type, reference_id, notes, created_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)`

	_, err := r.db.Exec(ctx, query,
		m.ID, m.TenantID, m.BranchID, m.ProductID, m.MovementType,
		m.QuantityDelta, m.ReferenceType, m.ReferenceID, m.Notes, m.CreatedAt,
	)
	if err != nil {
		return fmt.Errorf("insert movement: %w", err)
	}
	return nil
}
