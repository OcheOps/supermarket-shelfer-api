package service

import (
	"context"
	"log/slog"

	"github.com/google/uuid"
	"github.com/supermarket-shelfer/shelfer-api/internal/repository"
	"github.com/supermarket-shelfer/shelfer-api/internal/types"
)

type InsightsService struct {
	insights *repository.InsightsRepository
	log      *slog.Logger
}

func NewInsightsService(insights *repository.InsightsRepository, log *slog.Logger) *InsightsService {
	return &InsightsService{insights: insights, log: log}
}

func (s *InsightsService) QuickSearch(ctx context.Context, tenantID uuid.UUID, query string) ([]repository.SearchResult, error) {
	if len(query) < 2 {
		return nil, nil
	}
	return s.insights.QuickSearch(ctx, tenantID, query, 10)
}

func (s *InsightsService) GetLowStock(ctx context.Context, tenantID uuid.UUID, params types.PaginationParams) ([]repository.LowStockRow, int, error) {
	return s.insights.GetLowStock(ctx, tenantID, params)
}

func (s *InsightsService) GetDeadStock(ctx context.Context, tenantID uuid.UUID, days int, params types.PaginationParams) ([]repository.DeadStockRow, int, error) {
	if days <= 0 {
		days = 30
	}
	return s.insights.GetDeadStock(ctx, tenantID, days, params)
}

func (s *InsightsService) GetBranchComparison(ctx context.Context, tenantID uuid.UUID, from, to string) ([]repository.BranchComparisonRow, error) {
	return s.insights.GetBranchComparison(ctx, tenantID, from, to)
}
