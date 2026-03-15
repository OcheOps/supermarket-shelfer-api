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

type DeviceService struct {
	devices  *repository.DeviceRepository
	branches *repository.BranchRepository
	audit    *AuditService
	log      *slog.Logger
}

func NewDeviceService(devices *repository.DeviceRepository, branches *repository.BranchRepository, audit *AuditService, log *slog.Logger) *DeviceService {
	return &DeviceService{devices: devices, branches: branches, audit: audit, log: log}
}

type RegisterDeviceRequest struct {
	TenantID   uuid.UUID `json:"-"`
	ActorID    uuid.UUID `json:"-"`
	BranchID   uuid.UUID `json:"branch_id"`
	DeviceCode string    `json:"device_code"`
	AppVersion string    `json:"app_version"`
}

func (s *DeviceService) Register(ctx context.Context, req RegisterDeviceRequest) (*domain.Device, error) {
	_, err := s.branches.GetByID(ctx, req.TenantID, req.BranchID)
	if err != nil {
		return nil, fmt.Errorf("validate branch: %w", err)
	}

	now := timeutil.Now()
	device := &domain.Device{
		ID:         id.New(),
		TenantID:   req.TenantID,
		BranchID:   req.BranchID,
		DeviceCode: req.DeviceCode,
		AppVersion: req.AppVersion,
		IsActive:   true,
		CreatedAt:  now,
		UpdatedAt:  now,
	}

	if err := s.devices.Create(ctx, device); err != nil {
		return nil, fmt.Errorf("register device: %w", err)
	}

	s.log.Info("device registered", "device_id", device.ID, "branch_id", req.BranchID)
	s.audit.Record(ctx, req.TenantID, req.ActorID, "device.registered", "device", device.ID.String(), map[string]string{"code": req.DeviceCode})
	return device, nil
}

type HeartbeatRequest struct {
	TenantID   uuid.UUID `json:"-"`
	DeviceCode string    `json:"device_code"`
	AppVersion string    `json:"app_version"`
}

func (s *DeviceService) Heartbeat(ctx context.Context, req HeartbeatRequest) error {
	device, err := s.devices.GetByCode(ctx, req.TenantID, req.DeviceCode)
	if err != nil {
		return fmt.Errorf("find device: %w", err)
	}

	now := timeutil.Now()
	return s.devices.UpdateHeartbeat(ctx, device.ID, now, req.AppVersion)
}

func (s *DeviceService) ListByBranch(ctx context.Context, tenantID, branchID uuid.UUID, params types.PaginationParams) ([]domain.Device, int, error) {
	return s.devices.ListByBranch(ctx, tenantID, branchID, params)
}

func (s *DeviceService) Deactivate(ctx context.Context, tenantID, actorID, deviceID uuid.UUID) error {
	if err := s.devices.Deactivate(ctx, tenantID, deviceID); err != nil {
		return err
	}
	s.audit.Record(ctx, tenantID, actorID, "device.deactivated", "device", deviceID.String(), nil)
	return nil
}
