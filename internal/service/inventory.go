package service

import (
	"context"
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

type InventoryService struct {
	inventory *repository.InventoryRepository
	txm       *db.TxManager
	audit     *AuditService
	log       *slog.Logger
}

func NewInventoryService(inventory *repository.InventoryRepository, txm *db.TxManager, audit *AuditService, log *slog.Logger) *InventoryService {
	return &InventoryService{inventory: inventory, txm: txm, audit: audit, log: log}
}

func (s *InventoryService) ListByBranch(ctx context.Context, tenantID, branchID uuid.UUID, params types.PaginationParams) ([]domain.BranchInventory, int, error) {
	return s.inventory.ListByBranch(ctx, tenantID, branchID, params)
}

type AdjustInventoryRequest struct {
	TenantID  uuid.UUID `json:"-"`
	ActorID   uuid.UUID `json:"-"`
	BranchID  uuid.UUID `json:"branch_id"`
	ProductID uuid.UUID `json:"product_id"`
	Delta     int       `json:"delta"`
	Notes     string    `json:"notes"`
}

// Adjust performs a transactional inventory adjustment with locked reads.
func (s *InventoryService) Adjust(ctx context.Context, req AdjustInventoryRequest) (int, error) {
	var newQty int

	err := s.txm.RunInTx(ctx, func(tx pgx.Tx) error {
		txInv := repository.NewInventoryRepository(tx)

		qty, err := txInv.UpsertQuantityLocked(ctx, req.TenantID, req.BranchID, req.ProductID, req.Delta)
		if err != nil {
			return fmt.Errorf("adjust inventory: %w", err)
		}
		newQty = qty

		movement := &domain.InventoryMovement{
			ID:            id.New(),
			TenantID:      req.TenantID,
			BranchID:      req.BranchID,
			ProductID:     req.ProductID,
			MovementType:  domain.MovementAdjustment,
			QuantityDelta: req.Delta,
			ReferenceType: "manual",
			Notes:         req.Notes,
			CreatedAt:     timeutil.Now(),
		}

		return txInv.CreateMovement(ctx, movement)
	})

	if err != nil {
		return 0, err
	}

	s.log.Info("inventory adjusted", "product_id", req.ProductID, "branch_id", req.BranchID, "delta", req.Delta)
	s.audit.Record(ctx, req.TenantID, req.ActorID, "inventory.adjusted", "product", req.ProductID.String(),
		map[string]any{"branch_id": req.BranchID, "delta": req.Delta, "new_qty": newQty})
	return newQty, nil
}
