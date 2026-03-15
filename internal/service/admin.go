package service

import (
	"context"
	"log/slog"

	"github.com/google/uuid"
	"github.com/supermarket-shelfer/shelfer-api/internal/domain"
	"github.com/supermarket-shelfer/shelfer-api/internal/repository"
	"github.com/supermarket-shelfer/shelfer-api/internal/types"
)

type AdminService struct {
	admin *repository.AdminRepository
	log   *slog.Logger
}

func NewAdminService(admin *repository.AdminRepository, log *slog.Logger) *AdminService {
	return &AdminService{admin: admin, log: log}
}

// --- Overview ---

type AdminOverview struct {
	TotalTenants          int `json:"total_tenants"`
	ActiveSubscriptions   int `json:"active_subscriptions"`
	InactiveSubscriptions int `json:"inactive_subscriptions"`
	TotalBranches         int `json:"total_branches"`
	TotalUsers            int `json:"total_users"`
	TotalDevices          int `json:"total_devices"`
	StaleDevices          int `json:"stale_devices"`
	FailedSyncEvents      int `json:"failed_sync_events"`
	PendingPayments       int `json:"pending_payments"`
	RecentImports         int `json:"recent_imports"` // placeholder, always 0 for now
}

func (s *AdminService) GetOverview(ctx context.Context) (*AdminOverview, error) {
	row, err := s.admin.GetOverview(ctx, domain.DeviceStaleThreshold)
	if err != nil {
		return nil, err
	}

	return &AdminOverview{
		TotalTenants:          row.TotalTenants,
		ActiveSubscriptions:   row.ActiveSubscriptions,
		InactiveSubscriptions: row.InactiveSubscriptions,
		TotalBranches:         row.TotalBranches,
		TotalUsers:            row.TotalUsers,
		TotalDevices:          row.TotalDevices,
		StaleDevices:          row.StaleDevices,
		FailedSyncEvents:      row.FailedSyncEvents,
		PendingPayments:       row.PendingPayments,
		RecentImports:         0,
	}, nil
}

// --- Tenant list ---

func (s *AdminService) ListTenants(ctx context.Context, filter repository.TenantListFilter, params types.PaginationParams) ([]repository.AdminTenantRow, int, error) {
	return s.admin.ListTenants(ctx, filter, params)
}

// --- Tenant detail ---

func (s *AdminService) GetTenantDetail(ctx context.Context, tenantID uuid.UUID) (*repository.AdminTenantDetail, error) {
	return s.admin.GetTenantDetail(ctx, tenantID)
}

// --- Devices ---

func (s *AdminService) ListDevices(ctx context.Context, filter repository.AdminDeviceFilter, params types.PaginationParams) ([]repository.AdminDeviceRow, int, error) {
	return s.admin.ListDevices(ctx, filter, params)
}

// --- Sync events ---

func (s *AdminService) ListSyncEvents(ctx context.Context, filter repository.AdminSyncFilter, params types.PaginationParams) ([]repository.AdminSyncEventRow, int, error) {
	return s.admin.ListSyncEvents(ctx, filter, params)
}
