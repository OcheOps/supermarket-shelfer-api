package repository

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/supermarket-shelfer/shelfer-api/internal/domain"
	"github.com/supermarket-shelfer/shelfer-api/internal/platform/db"
	"github.com/supermarket-shelfer/shelfer-api/internal/types"
)

type SaleRepository struct {
	db db.DBTX
}

func NewSaleRepository(d db.DBTX) *SaleRepository {
	return &SaleRepository{db: d}
}

func (r *SaleRepository) Create(ctx context.Context, sale *domain.Sale) error {
	query := `INSERT INTO sales (id, tenant_id, branch_id, device_id, cashier_id, external_sale_ref, total_amount, payment_method, status, sold_at, created_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11)`

	_, err := r.db.Exec(ctx, query,
		sale.ID, sale.TenantID, sale.BranchID, sale.DeviceID, sale.CashierID,
		sale.ExternalSaleRef, sale.TotalAmount, sale.PaymentMethod,
		sale.Status, sale.SoldAt, sale.CreatedAt,
	)
	if err != nil {
		return fmt.Errorf("insert sale: %w", err)
	}
	return nil
}

func (r *SaleRepository) CreateItem(ctx context.Context, item *domain.SaleItem) error {
	query := `INSERT INTO sale_items (id, sale_id, product_id, quantity, unit_price, line_total, created_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7)`

	_, err := r.db.Exec(ctx, query,
		item.ID, item.SaleID, item.ProductID, item.Quantity,
		item.UnitPrice, item.LineTotal, item.CreatedAt,
	)
	if err != nil {
		return fmt.Errorf("insert sale item: %w", err)
	}
	return nil
}

func (r *SaleRepository) ListByTenant(ctx context.Context, tenantID uuid.UUID, params types.PaginationParams) ([]domain.Sale, int, error) {
	var total int
	if err := r.db.QueryRow(ctx, `SELECT COUNT(*) FROM sales WHERE tenant_id = $1`, tenantID).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("count sales: %w", err)
	}

	query := `SELECT id, tenant_id, branch_id, device_id, cashier_id, external_sale_ref, total_amount, payment_method, status, sold_at, created_at
		FROM sales WHERE tenant_id = $1 ORDER BY sold_at DESC LIMIT $2 OFFSET $3`

	rows, err := r.db.Query(ctx, query, tenantID, params.Limit(), params.Offset())
	if err != nil {
		return nil, 0, fmt.Errorf("list sales: %w", err)
	}
	defer rows.Close()

	var sales []domain.Sale
	for rows.Next() {
		var s domain.Sale
		if err := rows.Scan(&s.ID, &s.TenantID, &s.BranchID, &s.DeviceID, &s.CashierID,
			&s.ExternalSaleRef, &s.TotalAmount, &s.PaymentMethod, &s.Status,
			&s.SoldAt, &s.CreatedAt); err != nil {
			return nil, 0, fmt.Errorf("scan sale: %w", err)
		}
		sales = append(sales, s)
	}
	return sales, total, nil
}

type DailySummary struct {
	Date         string  `json:"date"`
	TotalSales   int     `json:"total_sales"`
	TotalRevenue float64 `json:"total_revenue"`
}

func (r *SaleRepository) GetByExternalRef(ctx context.Context, tenantID uuid.UUID, externalRef string) (*domain.Sale, error) {
	var s domain.Sale
	err := r.db.QueryRow(ctx,
		`SELECT id, tenant_id, branch_id, device_id, cashier_id, external_sale_ref, total_amount, payment_method, status, sold_at, created_at
		 FROM sales WHERE tenant_id = $1 AND external_sale_ref = $2`,
		tenantID, externalRef,
	).Scan(&s.ID, &s.TenantID, &s.BranchID, &s.DeviceID, &s.CashierID, &s.ExternalSaleRef,
		&s.TotalAmount, &s.PaymentMethod, &s.Status, &s.SoldAt, &s.CreatedAt)
	if err != nil {
		return nil, types.ErrNotFound
	}
	return &s, nil
}

func (r *SaleRepository) DailySummary(ctx context.Context, tenantID uuid.UUID, from, to time.Time) ([]DailySummary, error) {
	query := `SELECT DATE(sold_at) as sale_date, COUNT(*) as total_sales, COALESCE(SUM(total_amount), 0) as total_revenue
		FROM sales WHERE tenant_id = $1 AND sold_at >= $2 AND sold_at < $3
		GROUP BY DATE(sold_at) ORDER BY sale_date DESC`

	rows, err := r.db.Query(ctx, query, tenantID, from, to)
	if err != nil {
		return nil, fmt.Errorf("daily summary: %w", err)
	}
	defer rows.Close()

	var summaries []DailySummary
	for rows.Next() {
		var s DailySummary
		var date time.Time
		if err := rows.Scan(&date, &s.TotalSales, &s.TotalRevenue); err != nil {
			return nil, fmt.Errorf("scan summary: %w", err)
		}
		s.Date = date.Format("2006-01-02")
		summaries = append(summaries, s)
	}
	return summaries, nil
}
