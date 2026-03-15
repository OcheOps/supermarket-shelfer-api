package domain

import (
	"time"

	"github.com/google/uuid"
)

type Device struct {
	ID         uuid.UUID  `json:"id"`
	TenantID   uuid.UUID  `json:"tenant_id"`
	BranchID   uuid.UUID  `json:"branch_id"`
	DeviceCode string     `json:"device_code"`
	AppVersion string     `json:"app_version"`
	LastSeenAt *time.Time `json:"last_seen_at"`
	IsActive   bool       `json:"is_active"`
	CreatedAt  time.Time  `json:"created_at"`
	UpdatedAt  time.Time  `json:"updated_at"`
}
