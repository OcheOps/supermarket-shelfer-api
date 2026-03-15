package service

import (
	"context"
	"log/slog"
	"time"

	"github.com/google/uuid"
	"github.com/supermarket-shelfer/shelfer-api/internal/domain"
	"github.com/supermarket-shelfer/shelfer-api/internal/repository"
	"github.com/supermarket-shelfer/shelfer-api/internal/types"
)

type SaleService struct {
	sales *repository.SaleRepository
	log   *slog.Logger
}

func NewSaleService(sales *repository.SaleRepository, log *slog.Logger) *SaleService {
	return &SaleService{sales: sales, log: log}
}

func (s *SaleService) List(ctx context.Context, tenantID uuid.UUID, params types.PaginationParams) ([]domain.Sale, int, error) {
	return s.sales.ListByTenant(ctx, tenantID, params)
}

func (s *SaleService) DailySummary(ctx context.Context, tenantID uuid.UUID, from, to time.Time) ([]repository.DailySummary, error) {
	return s.sales.DailySummary(ctx, tenantID, from, to)
}
