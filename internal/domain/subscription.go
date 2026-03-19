package domain

import (
	"time"

	"github.com/google/uuid"
)

type SubscriptionTier string

const (
	TierSingle      SubscriptionTier = "single"
	TierMultiBranch SubscriptionTier = "multi_branch"
)

type SubscriptionStatus string

const (
	SubscriptionActive   SubscriptionStatus = "active"
	SubscriptionExpired  SubscriptionStatus = "expired"
	SubscriptionCanceled SubscriptionStatus = "canceled"
)

type Subscription struct {
	ID           uuid.UUID          `json:"id"`
	TenantID     uuid.UUID          `json:"tenant_id"`
	Tier         SubscriptionTier   `json:"tier"`
	Status       SubscriptionStatus `json:"status"`
	ExpiresAt    *time.Time         `json:"expires_at"`
	MaxBranches  int                `json:"max_branches"`
	MaxUsers     int                `json:"max_users"`
	FeaturesJSON map[string]bool    `json:"features"`
	CreatedAt    time.Time          `json:"created_at"`
	UpdatedAt    time.Time          `json:"updated_at"`
}

func (s *Subscription) IsActive() bool {
	if s.Status != SubscriptionActive {
		return false
	}
	if s.ExpiresAt != nil && s.ExpiresAt.Before(time.Now().UTC()) {
		return false
	}
	return true
}

func (s *Subscription) CanAddBranch(currentCount int) bool {
	return s.IsActive() && currentCount < s.MaxBranches
}

func (s *Subscription) CanAddUser(currentCount int) bool {
	return s.IsActive() && currentCount < s.MaxUsers
}

func (s *Subscription) HasFeature(feature string) bool {
	if s.FeaturesJSON == nil {
		return false
	}
	return s.FeaturesJSON[feature]
}

// Default subscription configs per tier.
func DefaultSubscription(tier SubscriptionTier) (maxBranches, maxUsers int, features map[string]bool) {
	switch tier {
	case TierMultiBranch:
		return 999, 999, map[string]bool{
			"branch_comparison":   true,
			"whatsapp_summary":    true,
			"advanced_reports":    true,
			"cross_branch_search": true,
		}
	default: // single — 1 branch, unlimited users
		return 1, 999, map[string]bool{
			"whatsapp_summary": true,
		}
	}
}
