package domain

import (
	"encoding/json"
	"time"

	"github.com/google/uuid"
)

type SyncEventStatus string

const (
	SyncPending   SyncEventStatus = "pending"
	SyncProcessed SyncEventStatus = "processed"
	SyncFailed    SyncEventStatus = "failed"
	SyncSkipped   SyncEventStatus = "skipped"
)

type SyncEvent struct {
	ID            uuid.UUID       `json:"id"`
	TenantID      uuid.UUID       `json:"tenant_id"`
	BranchID      uuid.UUID       `json:"branch_id"`
	DeviceID      uuid.UUID       `json:"device_id"`
	EventID       string          `json:"event_id"` // client-generated idempotency key
	EventType     string          `json:"event_type"`
	AggregateType string          `json:"aggregate_type"`
	AggregateID   string          `json:"aggregate_id"`
	PayloadJSON   json.RawMessage `json:"payload"`
	ReceivedAt    time.Time       `json:"received_at"`
	ProcessedAt   *time.Time      `json:"processed_at"`
	Status        SyncEventStatus `json:"status"`
	ErrorMessage  string          `json:"error_message"`
}
