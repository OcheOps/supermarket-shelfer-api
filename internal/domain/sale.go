package domain

import (
	"time"

	"github.com/google/uuid"
)

type SaleStatus string

const (
	SaleCompleted SaleStatus = "completed"
	SaleRefunded  SaleStatus = "refunded"
	SaleVoided    SaleStatus = "voided"
)

type Sale struct {
	ID              uuid.UUID  `json:"id"`
	TenantID        uuid.UUID  `json:"tenant_id"`
	BranchID        uuid.UUID  `json:"branch_id"`
	DeviceID        uuid.UUID  `json:"device_id"`
	CashierID       uuid.UUID  `json:"cashier_id"`
	ExternalSaleRef string     `json:"external_sale_ref"`
	TotalAmount     float64    `json:"total_amount"`
	PaymentMethod   string     `json:"payment_method"`
	Status          SaleStatus `json:"status"`
	SoldAt          time.Time  `json:"sold_at"`
	CreatedAt       time.Time  `json:"created_at"`
}

type SaleItem struct {
	ID        uuid.UUID `json:"id"`
	SaleID    uuid.UUID `json:"sale_id"`
	ProductID uuid.UUID `json:"product_id"`
	Quantity  int       `json:"quantity"`
	UnitPrice float64   `json:"unit_price"`
	LineTotal float64   `json:"line_total"`
	CreatedAt time.Time `json:"created_at"`
}
