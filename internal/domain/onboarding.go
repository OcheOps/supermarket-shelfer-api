package domain

import (
	"encoding/json"
	"time"

	"github.com/google/uuid"
)

type OnboardingStatus string

const (
	OnboardingNotStarted OnboardingStatus = "not_started"
	OnboardingInProgress OnboardingStatus = "in_progress"
	OnboardingCompleted  OnboardingStatus = "completed"
	OnboardingPaused     OnboardingStatus = "paused"
)

type OnboardingState struct {
	ID              uuid.UUID        `json:"id"`
	TenantID        uuid.UUID        `json:"tenant_id"`
	Status          OnboardingStatus `json:"status"`
	CurrentStep     string           `json:"current_step"`
	ProgressPercent int              `json:"progress_percent"`
	CompletedAt     *time.Time       `json:"completed_at"`
	CreatedAt       time.Time        `json:"created_at"`
	UpdatedAt       time.Time        `json:"updated_at"`
}

type ChecklistItemStatus string

const (
	ChecklistPending   ChecklistItemStatus = "pending"
	ChecklistCompleted ChecklistItemStatus = "completed"
	ChecklistSkipped   ChecklistItemStatus = "skipped"
)

// ChecklistItemKey identifies a specific onboarding step.
type ChecklistItemKey string

const (
	ItemAddBranch       ChecklistItemKey = "add_branch"
	ItemAddProducts     ChecklistItemKey = "add_products"
	ItemOpeningStock    ChecklistItemKey = "opening_stock"
	ItemAddCashier      ChecklistItemKey = "add_cashier"
	ItemEnableWhatsApp  ChecklistItemKey = "enable_whatsapp"
	ItemRegisterDevice  ChecklistItemKey = "register_device"
)

// RequiredItems are the items considered for progress calculation.
var RequiredItems = []ChecklistItemKey{
	ItemAddBranch,
	ItemAddProducts,
	ItemOpeningStock,
	ItemAddCashier,
	ItemRegisterDevice,
}

// AllItems includes optional items.
var AllItems = []ChecklistItemKey{
	ItemAddBranch,
	ItemAddProducts,
	ItemOpeningStock,
	ItemAddCashier,
	ItemEnableWhatsApp,
	ItemRegisterDevice,
}

type ChecklistItem struct {
	ID           uuid.UUID           `json:"id"`
	TenantID     uuid.UUID           `json:"tenant_id"`
	ItemKey      ChecklistItemKey    `json:"item_key"`
	Status       ChecklistItemStatus `json:"status"`
	CompletedAt  *time.Time          `json:"completed_at"`
	MetadataJSON json.RawMessage     `json:"metadata"`
	CreatedAt    time.Time           `json:"created_at"`
	UpdatedAt    time.Time           `json:"updated_at"`
}

// ReadinessSummary describes operational readiness.
type ReadinessSummary struct {
	HasBusinessProfile bool `json:"has_business_profile"`
	HasBranch          bool `json:"has_branch"`
	HasProducts        bool `json:"has_products"`
	HasOpeningStock    bool `json:"has_opening_stock"`
	HasCashier         bool `json:"has_cashier"`
	HasWhatsApp        bool `json:"has_whatsapp"`
	HasDevice          bool `json:"has_device"`
	IsReadyForDesktop  bool `json:"is_ready_for_desktop"`
	IsReadyForReporting bool `json:"is_ready_for_reporting"`
}
