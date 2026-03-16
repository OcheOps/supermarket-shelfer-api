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

type ProductRepository struct {
	db db.DBTX
}

func NewProductRepository(d db.DBTX) *ProductRepository {
	return &ProductRepository{db: d}
}

func (r *ProductRepository) Create(ctx context.Context, product *domain.Product) error {
	query := `INSERT INTO products (id, tenant_id, sku, barcode, name, category, base_price, cost_price, reorder_level, is_active, created_at, updated_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12)`

	_, err := r.db.Exec(ctx, query,
		product.ID, product.TenantID, product.SKU, product.Barcode,
		product.Name, product.Category, product.BasePrice, product.CostPrice,
		product.ReorderLevel, product.IsActive, product.CreatedAt, product.UpdatedAt,
	)
	if err != nil {
		return fmt.Errorf("insert product: %w", err)
	}
	return nil
}

func (r *ProductRepository) GetByID(ctx context.Context, tenantID, productID uuid.UUID) (*domain.Product, error) {
	query := `SELECT id, tenant_id, sku, barcode, name, category, base_price, cost_price, reorder_level, is_active, created_at, updated_at
		FROM products WHERE id = $1 AND tenant_id = $2`

	var p domain.Product
	err := r.db.QueryRow(ctx, query, productID, tenantID).Scan(
		&p.ID, &p.TenantID, &p.SKU, &p.Barcode, &p.Name, &p.Category,
		&p.BasePrice, &p.CostPrice, &p.ReorderLevel, &p.IsActive, &p.CreatedAt, &p.UpdatedAt,
	)
	if err != nil {
		if err == pgx.ErrNoRows {
			return nil, types.ErrNotFound
		}
		return nil, fmt.Errorf("get product: %w", err)
	}
	return &p, nil
}

func (r *ProductRepository) Update(ctx context.Context, product *domain.Product) error {
	query := `UPDATE products SET sku = $1, barcode = $2, name = $3, category = $4,
		base_price = $5, cost_price = $6, reorder_level = $7, is_active = $8, updated_at = $9
		WHERE id = $10 AND tenant_id = $11`

	result, err := r.db.Exec(ctx, query,
		product.SKU, product.Barcode, product.Name, product.Category,
		product.BasePrice, product.CostPrice, product.ReorderLevel,
		product.IsActive, product.UpdatedAt, product.ID, product.TenantID,
	)
	if err != nil {
		return fmt.Errorf("update product: %w", err)
	}
	if result.RowsAffected() == 0 {
		return types.ErrNotFound
	}
	return nil
}

func (r *ProductRepository) ListByTenant(ctx context.Context, tenantID uuid.UUID, activeOnly bool, params types.PaginationParams) ([]domain.Product, int, error) {
	filter := `WHERE tenant_id = $1`
	if activeOnly {
		filter += ` AND is_active = true`
	}

	var total int
	if err := r.db.QueryRow(ctx, `SELECT COUNT(*) FROM products `+filter, tenantID).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("count products: %w", err)
	}

	query := `SELECT id, tenant_id, sku, barcode, name, category, base_price, cost_price, reorder_level, is_active, created_at, updated_at
		FROM products ` + filter + ` ORDER BY name ASC LIMIT $2 OFFSET $3`

	rows, err := r.db.Query(ctx, query, tenantID, params.Limit(), params.Offset())
	if err != nil {
		return nil, 0, fmt.Errorf("list products: %w", err)
	}
	defer rows.Close()

	var products []domain.Product
	for rows.Next() {
		var p domain.Product
		if err := rows.Scan(&p.ID, &p.TenantID, &p.SKU, &p.Barcode, &p.Name, &p.Category,
			&p.BasePrice, &p.CostPrice, &p.ReorderLevel, &p.IsActive, &p.CreatedAt, &p.UpdatedAt); err != nil {
			return nil, 0, fmt.Errorf("scan product: %w", err)
		}
		products = append(products, p)
	}

	return products, total, nil
}

// ListByTenantFiltered supports search and updated_since filters.
func (r *ProductRepository) ListByTenantFiltered(ctx context.Context, tenantID uuid.UUID, search, updatedSince string, activeOnly bool, params types.PaginationParams) ([]domain.Product, int, error) {
	where := `WHERE tenant_id = $1`
	args := []any{tenantID}
	n := 2

	if activeOnly {
		where += ` AND is_active = true`
	}
	if search != "" {
		where += fmt.Sprintf(` AND (name ILIKE $%d OR sku ILIKE $%d OR barcode = $%d)`, n, n, n+1)
		args = append(args, "%"+search+"%", search)
		n += 2
	}
	if updatedSince != "" {
		where += fmt.Sprintf(` AND updated_at > $%d`, n)
		args = append(args, updatedSince)
		n++
	}

	var total int
	r.db.QueryRow(ctx, `SELECT COUNT(*) FROM products `+where, args...).Scan(&total)

	q := fmt.Sprintf(`SELECT id, tenant_id, sku, barcode, name, category, base_price, cost_price, reorder_level, is_active, created_at, updated_at
		FROM products %s ORDER BY updated_at ASC LIMIT $%d OFFSET $%d`, where, n, n+1)
	listArgs := append(args, params.Limit(), params.Offset())

	rows, err := r.db.Query(ctx, q, listArgs...)
	if err != nil {
		return nil, 0, fmt.Errorf("list products filtered: %w", err)
	}
	defer rows.Close()

	var products []domain.Product
	for rows.Next() {
		var p domain.Product
		if err := rows.Scan(&p.ID, &p.TenantID, &p.SKU, &p.Barcode, &p.Name, &p.Category,
			&p.BasePrice, &p.CostPrice, &p.ReorderLevel, &p.IsActive, &p.CreatedAt, &p.UpdatedAt); err != nil {
			return nil, 0, fmt.Errorf("scan product: %w", err)
		}
		products = append(products, p)
	}
	return products, total, nil
}

func (r *ProductRepository) Deactivate(ctx context.Context, tenantID, productID uuid.UUID) error {
	query := `UPDATE products SET is_active = false, updated_at = $1 WHERE id = $2 AND tenant_id = $3`
	result, err := r.db.Exec(ctx, query, timeutil.Now(), productID, tenantID)
	if err != nil {
		return fmt.Errorf("deactivate product: %w", err)
	}
	if result.RowsAffected() == 0 {
		return types.ErrNotFound
	}
	return nil
}
