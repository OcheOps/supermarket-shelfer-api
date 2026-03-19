package domain

import (
	"time"

	"github.com/google/uuid"
)

type BranchInventory struct {
	ID             uuid.UUID `json:"id"`
	TenantID       uuid.UUID `json:"tenant_id"`
	BranchID       uuid.UUID `json:"branch_id"`
	ProductID      uuid.UUID `json:"product_id"`
	ProductName    string    `json:"product_name"`
	ProductSKU     string    `json:"product_sku"`
	QuantityOnHand int       `json:"quantity_on_hand"`
	ReorderLevel   int       `json:"reorder_level"`
	UpdatedAt      time.Time `json:"updated_at"`
}

type MovementType string

const (
	MovementSale       MovementType = "sale"
	MovementAdjustment MovementType = "adjustment"
	MovementRestock    MovementType = "restock"
	MovementReturn     MovementType = "return"
)

type InventoryMovement struct {
	ID            uuid.UUID    `json:"id"`
	TenantID      uuid.UUID    `json:"tenant_id"`
	BranchID      uuid.UUID    `json:"branch_id"`
	ProductID     uuid.UUID    `json:"product_id"`
	MovementType  MovementType `json:"movement_type"`
	QuantityDelta int          `json:"quantity_delta"`
	ReferenceType string       `json:"reference_type"`
	ReferenceID   string       `json:"reference_id"`
	Notes         string       `json:"notes"`
	CreatedAt     time.Time    `json:"created_at"`
}
