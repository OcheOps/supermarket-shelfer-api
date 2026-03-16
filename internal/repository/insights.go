package repository

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/supermarket-shelfer/shelfer-api/internal/platform/db"
	"github.com/supermarket-shelfer/shelfer-api/internal/types"
)

type InsightsRepository struct {
	db db.DBTX
}

func NewInsightsRepository(d db.DBTX) *InsightsRepository {
	return &InsightsRepository{db: d}
}

// --- Quick Search ---

type SearchResult struct {
	ID         string `json:"id"`
	Type       string `json:"type"` // product, user, branch
	Name       string `json:"name"`
	Subtitle   string `json:"subtitle"`
}

func (r *InsightsRepository) QuickSearch(ctx context.Context, tenantID uuid.UUID, query string, limit int) ([]SearchResult, error) {
	var results []SearchResult
	q := "%" + query + "%"

	// Products
	rows, err := r.db.Query(ctx,
		`SELECT id, 'product', name, sku FROM products WHERE tenant_id = $1 AND is_active = true AND (name ILIKE $2 OR sku ILIKE $2 OR barcode = $3) ORDER BY name LIMIT $4`,
		tenantID, q, query, limit,
	)
	if err == nil {
		defer rows.Close()
		for rows.Next() {
			var sr SearchResult
			rows.Scan(&sr.ID, &sr.Type, &sr.Name, &sr.Subtitle)
			results = append(results, sr)
		}
	}

	// Users
	rows2, err := r.db.Query(ctx,
		`SELECT id, 'user', name, email FROM users WHERE tenant_id = $1 AND is_active = true AND (name ILIKE $2 OR email ILIKE $2) ORDER BY name LIMIT $3`,
		tenantID, q, limit,
	)
	if err == nil {
		defer rows2.Close()
		for rows2.Next() {
			var sr SearchResult
			rows2.Scan(&sr.ID, &sr.Type, &sr.Name, &sr.Subtitle)
			results = append(results, sr)
		}
	}

	// Branches
	rows3, err := r.db.Query(ctx,
		`SELECT id, 'branch', name, code FROM branches WHERE tenant_id = $1 AND is_active = true AND (name ILIKE $2 OR code ILIKE $2) ORDER BY name LIMIT $3`,
		tenantID, q, limit,
	)
	if err == nil {
		defer rows3.Close()
		for rows3.Next() {
			var sr SearchResult
			rows3.Scan(&sr.ID, &sr.Type, &sr.Name, &sr.Subtitle)
			results = append(results, sr)
		}
	}

	return results, nil
}

// --- Low Stock Summary ---

type LowStockRow struct {
	ProductID      uuid.UUID `json:"product_id"`
	ProductName    string    `json:"product_name"`
	SKU            string    `json:"sku"`
	BranchID       uuid.UUID `json:"branch_id"`
	BranchName     string    `json:"branch_name"`
	QuantityOnHand int       `json:"quantity_on_hand"`
	ReorderLevel   int       `json:"reorder_level"`
}

func (r *InsightsRepository) GetLowStock(ctx context.Context, tenantID uuid.UUID, params types.PaginationParams) ([]LowStockRow, int, error) {
	var total int
	r.db.QueryRow(ctx,
		`SELECT COUNT(*) FROM branch_inventory bi
		 JOIN products p ON p.id = bi.product_id
		 WHERE bi.tenant_id = $1 AND p.reorder_level > 0 AND bi.quantity_on_hand <= p.reorder_level`,
		tenantID,
	).Scan(&total)

	rows, err := r.db.Query(ctx,
		`SELECT p.id, p.name, p.sku, bi.branch_id, b.name, bi.quantity_on_hand, p.reorder_level
		 FROM branch_inventory bi
		 JOIN products p ON p.id = bi.product_id
		 JOIN branches b ON b.id = bi.branch_id
		 WHERE bi.tenant_id = $1 AND p.reorder_level > 0 AND bi.quantity_on_hand <= p.reorder_level
		 ORDER BY bi.quantity_on_hand ASC LIMIT $2 OFFSET $3`,
		tenantID, params.Limit(), params.Offset(),
	)
	if err != nil {
		return nil, 0, fmt.Errorf("low stock: %w", err)
	}
	defer rows.Close()

	var items []LowStockRow
	for rows.Next() {
		var i LowStockRow
		rows.Scan(&i.ProductID, &i.ProductName, &i.SKU, &i.BranchID, &i.BranchName, &i.QuantityOnHand, &i.ReorderLevel)
		items = append(items, i)
	}
	return items, total, nil
}

// --- Dead Stock ---

type DeadStockRow struct {
	ProductID      uuid.UUID `json:"product_id"`
	ProductName    string    `json:"product_name"`
	SKU            string    `json:"sku"`
	BranchID       uuid.UUID `json:"branch_id"`
	BranchName     string    `json:"branch_name"`
	QuantityOnHand int       `json:"quantity_on_hand"`
	LastSoldAt     *string   `json:"last_sold_at"`
}

func (r *InsightsRepository) GetDeadStock(ctx context.Context, tenantID uuid.UUID, daysSinceLastSale int, params types.PaginationParams) ([]DeadStockRow, int, error) {
	cutoff := time.Now().UTC().AddDate(0, 0, -daysSinceLastSale).Format(time.RFC3339)

	var total int
	r.db.QueryRow(ctx,
		`SELECT COUNT(*) FROM branch_inventory bi
		 JOIN products p ON p.id = bi.product_id
		 WHERE bi.tenant_id = $1 AND bi.quantity_on_hand > 0
		 AND NOT EXISTS (
			SELECT 1 FROM sale_items si JOIN sales s ON s.id = si.sale_id
			WHERE si.product_id = p.id AND s.tenant_id = $1 AND s.sold_at >= $2
		 )`,
		tenantID, cutoff,
	).Scan(&total)

	rows, err := r.db.Query(ctx,
		`SELECT p.id, p.name, p.sku, bi.branch_id, b.name, bi.quantity_on_hand,
			(SELECT MAX(s.sold_at) FROM sale_items si JOIN sales s ON s.id = si.sale_id WHERE si.product_id = p.id AND s.tenant_id = $1)
		 FROM branch_inventory bi
		 JOIN products p ON p.id = bi.product_id
		 JOIN branches b ON b.id = bi.branch_id
		 WHERE bi.tenant_id = $1 AND bi.quantity_on_hand > 0
		 AND NOT EXISTS (
			SELECT 1 FROM sale_items si JOIN sales s ON s.id = si.sale_id
			WHERE si.product_id = p.id AND s.tenant_id = $1 AND s.sold_at >= $2
		 )
		 ORDER BY bi.quantity_on_hand DESC LIMIT $3 OFFSET $4`,
		tenantID, cutoff, params.Limit(), params.Offset(),
	)
	if err != nil {
		return nil, 0, fmt.Errorf("dead stock: %w", err)
	}
	defer rows.Close()

	var items []DeadStockRow
	for rows.Next() {
		var i DeadStockRow
		rows.Scan(&i.ProductID, &i.ProductName, &i.SKU, &i.BranchID, &i.BranchName, &i.QuantityOnHand, &i.LastSoldAt)
		items = append(items, i)
	}
	return items, total, nil
}

// --- Branch Comparison ---

type BranchComparisonRow struct {
	BranchID     uuid.UUID `json:"branch_id"`
	BranchName   string    `json:"branch_name"`
	TotalSales   int       `json:"total_sales"`
	TotalRevenue float64   `json:"total_revenue"`
	ProductCount int       `json:"product_count"`
	LowStockCount int      `json:"low_stock_count"`
}

func (r *InsightsRepository) GetBranchComparison(ctx context.Context, tenantID uuid.UUID, fromDate, toDate string) ([]BranchComparisonRow, error) {
	rows, err := r.db.Query(ctx,
		`SELECT b.id, b.name,
			COALESCE((SELECT COUNT(*) FROM sales s WHERE s.branch_id = b.id AND s.tenant_id = $1 AND s.sold_at >= $2 AND s.sold_at < $3), 0),
			COALESCE((SELECT SUM(s.total_amount) FROM sales s WHERE s.branch_id = b.id AND s.tenant_id = $1 AND s.sold_at >= $2 AND s.sold_at < $3), 0),
			COALESCE((SELECT COUNT(*) FROM branch_inventory bi WHERE bi.branch_id = b.id), 0),
			COALESCE((SELECT COUNT(*) FROM branch_inventory bi JOIN products p ON p.id = bi.product_id WHERE bi.branch_id = b.id AND p.reorder_level > 0 AND bi.quantity_on_hand <= p.reorder_level), 0)
		 FROM branches b WHERE b.tenant_id = $1 AND b.is_active = true ORDER BY b.name`,
		tenantID, fromDate, toDate,
	)
	if err != nil {
		return nil, fmt.Errorf("branch comparison: %w", err)
	}
	defer rows.Close()

	var results []BranchComparisonRow
	for rows.Next() {
		var r BranchComparisonRow
		rows.Scan(&r.BranchID, &r.BranchName, &r.TotalSales, &r.TotalRevenue, &r.ProductCount, &r.LowStockCount)
		results = append(results, r)
	}
	return results, nil
}

// --- Products updated since (for POS incremental sync) ---

func (r *InsightsRepository) GetProductsUpdatedSince(ctx context.Context, tenantID uuid.UUID, since string, limit int) ([]struct {
	ID        uuid.UUID `json:"id"`
	UpdatedAt string    `json:"updated_at"`
}, int, error) {
	// Count
	var total int
	r.db.QueryRow(ctx,
		`SELECT COUNT(*) FROM products WHERE tenant_id = $1 AND updated_at > $2`,
		tenantID, since,
	).Scan(&total)

	rows, err := r.db.Query(ctx,
		`SELECT id, updated_at FROM products WHERE tenant_id = $1 AND updated_at > $2 ORDER BY updated_at ASC LIMIT $3`,
		tenantID, since, limit,
	)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	var results []struct {
		ID        uuid.UUID `json:"id"`
		UpdatedAt string    `json:"updated_at"`
	}
	for rows.Next() {
		var r struct {
			ID        uuid.UUID `json:"id"`
			UpdatedAt string    `json:"updated_at"`
		}
		rows.Scan(&r.ID, &r.UpdatedAt)
		results = append(results, r)
	}
	return results, total, nil
}
