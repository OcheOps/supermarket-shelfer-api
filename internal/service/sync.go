package service

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/supermarket-shelfer/shelfer-api/internal/domain"
	"github.com/supermarket-shelfer/shelfer-api/internal/platform/db"
	"github.com/supermarket-shelfer/shelfer-api/internal/platform/id"
	"github.com/supermarket-shelfer/shelfer-api/internal/platform/timeutil"
	"github.com/supermarket-shelfer/shelfer-api/internal/repository"
	"github.com/supermarket-shelfer/shelfer-api/internal/types"
)

// EventPublisher pushes real-time events to connected clients (e.g. SSE broker).
type EventPublisher interface {
	Publish(tenantID uuid.UUID, eventType string, payload any)
}

type SyncService struct {
	syncEvents *repository.SyncEventRepository
	devices    *repository.DeviceRepository
	activity   *repository.ActivityRepository
	txm        *db.TxManager
	publisher  EventPublisher
	log        *slog.Logger
}

func NewSyncService(
	syncEvents *repository.SyncEventRepository,
	devices *repository.DeviceRepository,
	activity *repository.ActivityRepository,
	txm *db.TxManager,
	publisher EventPublisher,
	log *slog.Logger,
) *SyncService {
	return &SyncService{
		syncEvents: syncEvents,
		devices:    devices,
		activity:   activity,
		txm:        txm,
		publisher:  publisher,
		log:        log,
	}
}

type SyncEventInput struct {
	EventID       string          `json:"event_id"`
	EventType     string          `json:"event_type"`
	AggregateType string          `json:"aggregate_type"`
	AggregateID   string          `json:"aggregate_id"`
	Payload       json.RawMessage `json:"payload"`
}

type SyncBatchRequest struct {
	TenantID uuid.UUID        `json:"-"`
	BranchID uuid.UUID        `json:"-"`
	DeviceID uuid.UUID        `json:"-"`
	Events   []SyncEventInput `json:"events"`
}

type SyncEventResult struct {
	EventID string `json:"event_id"`
	Status  string `json:"status"`
	Error   string `json:"error,omitempty"`
}

type SyncBatchResponse struct {
	Results []SyncEventResult `json:"results"`
}

func (s *SyncService) ProcessBatch(ctx context.Context, req SyncBatchRequest) (*SyncBatchResponse, error) {
	var results []SyncEventResult

	for _, input := range req.Events {
		result := s.processEvent(ctx, req.TenantID, req.BranchID, req.DeviceID, input)
		results = append(results, result)
	}

	return &SyncBatchResponse{Results: results}, nil
}

func (s *SyncService) processEvent(ctx context.Context, tenantID, branchID, deviceID uuid.UUID, input SyncEventInput) SyncEventResult {
	existingStatus, err := s.syncEvents.GetStatusByEventID(ctx, tenantID, deviceID, input.EventID)
	if err != nil {
		return SyncEventResult{EventID: input.EventID, Status: "error", Error: "idempotency check failed"}
	}

	switch existingStatus {
	case domain.SyncProcessed:
		return SyncEventResult{EventID: input.EventID, Status: "skipped", Error: "duplicate event"}
	case domain.SyncPending, domain.SyncSkipped:
		return SyncEventResult{EventID: input.EventID, Status: "skipped", Error: "event already queued"}
	case domain.SyncFailed:
		// Allow retry
	case "":
		// New event
	}

	now := timeutil.Now()
	eventID := id.New()
	event := &domain.SyncEvent{
		ID:            eventID,
		TenantID:      tenantID,
		BranchID:      branchID,
		DeviceID:      deviceID,
		EventID:       input.EventID,
		EventType:     input.EventType,
		AggregateType: input.AggregateType,
		AggregateID:   input.AggregateID,
		PayloadJSON:   input.Payload,
		ReceivedAt:    now,
		Status:        domain.SyncPending,
	}

	txErr := s.txm.RunInTx(ctx, func(tx pgx.Tx) error {
		txSync := repository.NewSyncEventRepository(tx)
		txSales := repository.NewSaleRepository(tx)
		txInv := repository.NewInventoryRepository(tx)
		txDevices := repository.NewDeviceRepository(tx)

		if existingStatus == domain.SyncFailed {
			_, _ = tx.Exec(ctx, `DELETE FROM sync_events WHERE tenant_id = $1 AND device_id = $2 AND event_id = $3`,
				tenantID, deviceID, input.EventID)
		}

		if err := txSync.Create(ctx, event); err != nil {
			return fmt.Errorf("store sync event: %w", err)
		}

		switch input.EventType {
		case "sale.created":
			if err := processSaleCreated(ctx, txSales, txInv, tenantID, branchID, deviceID, input.Payload); err != nil {
				return err
			}
		case "inventory.adjusted":
			if err := processInventoryAdjusted(ctx, txInv, tenantID, branchID, input.Payload); err != nil {
				return err
			}
		case "device.heartbeat":
			if err := processDeviceHeartbeat(ctx, txDevices, deviceID, input.Payload); err != nil {
				return err
			}
		default:
			return fmt.Errorf("unknown event type: %s", input.EventType)
		}

		return txSync.MarkProcessed(ctx, eventID, timeutil.Now())
	})

	if txErr != nil {
		_ = s.syncEvents.MarkFailed(ctx, eventID, txErr.Error())
		s.log.Error("sync event failed", "event_id", input.EventID, "type", input.EventType, "error", txErr)
		return SyncEventResult{EventID: input.EventID, Status: "failed", Error: txErr.Error()}
	}

	// Activity log for sales
	if input.EventType == "sale.created" && s.activity != nil {
		var p SaleCreatedPayload
		json.Unmarshal(input.Payload, &p)
		s.activity.Log(ctx, tenantID, p.CashierID, "", "cashier", "sale_created",
			fmt.Sprintf("Sale %s — ₦%.0f", p.ExternalSaleRef, p.TotalAmount))
	}

	// Publish to SSE after successful commit
	if s.publisher != nil {
		s.publisher.Publish(tenantID, input.EventType, map[string]any{
			"event_id":  input.EventID,
			"branch_id": branchID,
			"device_id": deviceID,
		})
	}

	return SyncEventResult{EventID: input.EventID, Status: "processed"}
}

// ValidateDevice checks device belongs to tenant and is active.
func (s *SyncService) ValidateDevice(ctx context.Context, tenantID, deviceID uuid.UUID) (*domain.Device, error) {
	device, err := s.devices.GetByID(ctx, tenantID, deviceID)
	if err != nil {
		return nil, types.ErrNotFound
	}
	if !device.IsActive {
		return nil, types.ErrForbidden
	}
	return device, nil
}

// --- Event processors ---

type SaleCreatedPayload struct {
	ExternalSaleRef string            `json:"external_sale_ref"`
	CashierID       uuid.UUID         `json:"cashier_id"`
	TotalAmount     float64           `json:"total_amount"`
	PaymentMethod   string            `json:"payment_method"`
	SoldAt          string            `json:"sold_at"`
	Items           []SaleItemPayload `json:"items"`
}

type SaleItemPayload struct {
	ProductID uuid.UUID `json:"product_id"`
	Quantity  int       `json:"quantity"`
	UnitPrice float64   `json:"unit_price"`
	LineTotal float64   `json:"line_total"`
}

func processSaleCreated(ctx context.Context, sales *repository.SaleRepository, inv *repository.InventoryRepository, tenantID, branchID, deviceID uuid.UUID, payload json.RawMessage) error {
	var p SaleCreatedPayload
	if err := json.Unmarshal(payload, &p); err != nil {
		return fmt.Errorf("unmarshal sale payload: %w", err)
	}

	now := timeutil.Now()
	soldAt, err := timeutil.ParseTime(p.SoldAt)
	if err != nil {
		soldAt = now
	}

	saleID := id.New()
	sale := &domain.Sale{
		ID: saleID, TenantID: tenantID, BranchID: branchID, DeviceID: deviceID,
		CashierID: p.CashierID, ExternalSaleRef: p.ExternalSaleRef,
		TotalAmount: p.TotalAmount, PaymentMethod: p.PaymentMethod,
		Status: domain.SaleCompleted, SoldAt: soldAt, CreatedAt: now,
	}

	if err := sales.Create(ctx, sale); err != nil {
		return fmt.Errorf("create sale: %w", err)
	}

	for _, item := range p.Items {
		saleItem := &domain.SaleItem{
			ID: id.New(), SaleID: saleID, ProductID: item.ProductID,
			Quantity: item.Quantity, UnitPrice: item.UnitPrice, LineTotal: item.LineTotal, CreatedAt: now,
		}
		if err := sales.CreateItem(ctx, saleItem); err != nil {
			return fmt.Errorf("create sale item: %w", err)
		}

		if _, err := inv.UpsertQuantityLocked(ctx, tenantID, branchID, item.ProductID, -item.Quantity); err != nil {
			return fmt.Errorf("decrement inventory for product %s: %w", item.ProductID, err)
		}

		movement := &domain.InventoryMovement{
			ID: id.New(), TenantID: tenantID, BranchID: branchID, ProductID: item.ProductID,
			MovementType: domain.MovementSale, QuantityDelta: -item.Quantity,
			ReferenceType: "sale", ReferenceID: saleID.String(), CreatedAt: now,
		}
		if err := inv.CreateMovement(ctx, movement); err != nil {
			return fmt.Errorf("create sale movement: %w", err)
		}
	}

	return nil
}

type InventoryAdjustedPayload struct {
	ProductID uuid.UUID `json:"product_id"`
	Delta     int       `json:"delta"`
	Notes     string    `json:"notes"`
}

func processInventoryAdjusted(ctx context.Context, inv *repository.InventoryRepository, tenantID, branchID uuid.UUID, payload json.RawMessage) error {
	var p InventoryAdjustedPayload
	if err := json.Unmarshal(payload, &p); err != nil {
		return fmt.Errorf("unmarshal inventory payload: %w", err)
	}

	if _, err := inv.UpsertQuantityLocked(ctx, tenantID, branchID, p.ProductID, p.Delta); err != nil {
		return fmt.Errorf("adjust inventory: %w", err)
	}

	movement := &domain.InventoryMovement{
		ID: id.New(), TenantID: tenantID, BranchID: branchID, ProductID: p.ProductID,
		MovementType: domain.MovementAdjustment, QuantityDelta: p.Delta,
		ReferenceType: "sync", Notes: p.Notes, CreatedAt: timeutil.Now(),
	}

	return inv.CreateMovement(ctx, movement)
}

type DeviceHeartbeatPayload struct {
	AppVersion string `json:"app_version"`
}

func processDeviceHeartbeat(ctx context.Context, devices *repository.DeviceRepository, deviceID uuid.UUID, payload json.RawMessage) error {
	var p DeviceHeartbeatPayload
	if err := json.Unmarshal(payload, &p); err != nil {
		return fmt.Errorf("unmarshal heartbeat payload: %w", err)
	}

	return devices.UpdateHeartbeat(ctx, deviceID, timeutil.Now(), p.AppVersion)
}
