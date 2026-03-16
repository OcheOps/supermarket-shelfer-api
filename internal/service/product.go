package service

import (
	"context"
	"fmt"
	"log/slog"

	"github.com/google/uuid"
	"github.com/supermarket-shelfer/shelfer-api/internal/domain"
	"github.com/supermarket-shelfer/shelfer-api/internal/platform/id"
	"github.com/supermarket-shelfer/shelfer-api/internal/platform/timeutil"
	"github.com/supermarket-shelfer/shelfer-api/internal/repository"
	"github.com/supermarket-shelfer/shelfer-api/internal/types"
)

type ProductService struct {
	products *repository.ProductRepository
	audit    *AuditService
	log      *slog.Logger
}

func NewProductService(products *repository.ProductRepository, audit *AuditService, log *slog.Logger) *ProductService {
	return &ProductService{products: products, audit: audit, log: log}
}

type CreateProductRequest struct {
	TenantID     uuid.UUID `json:"-"`
	ActorID      uuid.UUID `json:"-"`
	SKU          string    `json:"sku"`
	Barcode      string    `json:"barcode"`
	Name         string    `json:"name"`
	Category     string    `json:"category"`
	BasePrice    float64   `json:"base_price"`
	CostPrice    float64   `json:"cost_price"`
	ReorderLevel int       `json:"reorder_level"`
}

type UpdateProductRequest struct {
	TenantID     uuid.UUID `json:"-"`
	ActorID      uuid.UUID `json:"-"`
	ProductID    uuid.UUID `json:"-"`
	SKU          string    `json:"sku"`
	Barcode      string    `json:"barcode"`
	Name         string    `json:"name"`
	Category     string    `json:"category"`
	BasePrice    float64   `json:"base_price"`
	CostPrice    float64   `json:"cost_price"`
	ReorderLevel int       `json:"reorder_level"`
	IsActive     bool      `json:"is_active"`
}

func (s *ProductService) Create(ctx context.Context, req CreateProductRequest) (*domain.Product, error) {
	now := timeutil.Now()
	product := &domain.Product{
		ID:           id.New(),
		TenantID:     req.TenantID,
		SKU:          req.SKU,
		Barcode:      req.Barcode,
		Name:         req.Name,
		Category:     req.Category,
		BasePrice:    req.BasePrice,
		CostPrice:    req.CostPrice,
		ReorderLevel: req.ReorderLevel,
		IsActive:     true,
		CreatedAt:    now,
		UpdatedAt:    now,
	}

	if err := s.products.Create(ctx, product); err != nil {
		return nil, fmt.Errorf("create product: %w", err)
	}

	s.log.Info("product created", "product_id", product.ID, "tenant_id", req.TenantID)
	s.audit.Record(ctx, req.TenantID, req.ActorID, "product.created", "product", product.ID.String(), map[string]string{"sku": req.SKU})
	return product, nil
}

func (s *ProductService) Update(ctx context.Context, req UpdateProductRequest) (*domain.Product, error) {
	existing, err := s.products.GetByID(ctx, req.TenantID, req.ProductID)
	if err != nil {
		return nil, err
	}

	existing.SKU = req.SKU
	existing.Barcode = req.Barcode
	existing.Name = req.Name
	existing.Category = req.Category
	existing.BasePrice = req.BasePrice
	existing.CostPrice = req.CostPrice
	existing.ReorderLevel = req.ReorderLevel
	existing.IsActive = req.IsActive
	existing.UpdatedAt = timeutil.Now()

	if err := s.products.Update(ctx, existing); err != nil {
		return nil, fmt.Errorf("update product: %w", err)
	}

	s.audit.Record(ctx, req.TenantID, req.ActorID, "product.updated", "product", req.ProductID.String(), nil)
	return existing, nil
}

func (s *ProductService) GetByID(ctx context.Context, tenantID, productID uuid.UUID) (*domain.Product, error) {
	return s.products.GetByID(ctx, tenantID, productID)
}

func (s *ProductService) List(ctx context.Context, tenantID uuid.UUID, activeOnly bool, params types.PaginationParams) ([]domain.Product, int, error) {
	return s.products.ListByTenant(ctx, tenantID, activeOnly, params)
}

func (s *ProductService) ListFiltered(ctx context.Context, tenantID uuid.UUID, search, updatedSince string, activeOnly bool, params types.PaginationParams) ([]domain.Product, int, error) {
	return s.products.ListByTenantFiltered(ctx, tenantID, search, updatedSince, activeOnly, params)
}

func (s *ProductService) Deactivate(ctx context.Context, tenantID, actorID, productID uuid.UUID) error {
	if err := s.products.Deactivate(ctx, tenantID, productID); err != nil {
		return err
	}
	s.audit.Record(ctx, tenantID, actorID, "product.deactivated", "product", productID.String(), nil)
	return nil
}
