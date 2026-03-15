package domain

import (
	"testing"
	"time"
)

func TestSubscription_IsActive(t *testing.T) {
	tests := []struct {
		name     string
		sub      Subscription
		expected bool
	}{
		{
			name:     "active with no expiry",
			sub:      Subscription{Status: SubscriptionActive},
			expected: true,
		},
		{
			name: "active with future expiry",
			sub: Subscription{
				Status:    SubscriptionActive,
				ExpiresAt: timePtr(time.Now().UTC().Add(24 * time.Hour)),
			},
			expected: true,
		},
		{
			name: "active but expired",
			sub: Subscription{
				Status:    SubscriptionActive,
				ExpiresAt: timePtr(time.Now().UTC().Add(-1 * time.Hour)),
			},
			expected: false,
		},
		{
			name:     "canceled status",
			sub:      Subscription{Status: SubscriptionCanceled},
			expected: false,
		},
		{
			name:     "expired status",
			sub:      Subscription{Status: SubscriptionExpired},
			expected: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.sub.IsActive(); got != tt.expected {
				t.Errorf("IsActive() = %v, want %v", got, tt.expected)
			}
		})
	}
}

func TestSubscription_CanAddBranch(t *testing.T) {
	sub := Subscription{
		Status:      SubscriptionActive,
		MaxBranches: 3,
	}

	if !sub.CanAddBranch(0) {
		t.Error("should allow adding branch when count is 0")
	}
	if !sub.CanAddBranch(2) {
		t.Error("should allow adding branch when count is below max")
	}
	if sub.CanAddBranch(3) {
		t.Error("should not allow adding branch when count equals max")
	}
	if sub.CanAddBranch(5) {
		t.Error("should not allow adding branch when count exceeds max")
	}
}

func TestSubscription_CanAddUser(t *testing.T) {
	sub := Subscription{
		Status:   SubscriptionActive,
		MaxUsers: 5,
	}

	if !sub.CanAddUser(4) {
		t.Error("should allow adding user when below max")
	}
	if sub.CanAddUser(5) {
		t.Error("should not allow adding user when at max")
	}
}

func TestSubscription_CanAddBranch_InactiveSub(t *testing.T) {
	sub := Subscription{
		Status:      SubscriptionExpired,
		MaxBranches: 10,
	}

	if sub.CanAddBranch(0) {
		t.Error("should not allow adding branch on expired subscription")
	}
}

func TestSubscription_HasFeature(t *testing.T) {
	sub := Subscription{
		FeaturesJSON: map[string]bool{
			"whatsapp_summary": true,
			"advanced_reports": false,
		},
	}

	if !sub.HasFeature("whatsapp_summary") {
		t.Error("should have whatsapp_summary feature")
	}
	if sub.HasFeature("advanced_reports") {
		t.Error("should not have advanced_reports (set to false)")
	}
	if sub.HasFeature("nonexistent") {
		t.Error("should not have nonexistent feature")
	}
}

func TestDefaultSubscription_SingleTier(t *testing.T) {
	maxBranches, maxUsers, features := DefaultSubscription(TierSingle)

	if maxBranches != 1 {
		t.Errorf("single tier: maxBranches = %d, want 1", maxBranches)
	}
	if maxUsers != 5 {
		t.Errorf("single tier: maxUsers = %d, want 5", maxUsers)
	}
	if !features["whatsapp_summary"] {
		t.Error("single tier should have whatsapp_summary")
	}
	if features["branch_comparison"] {
		t.Error("single tier should not have branch_comparison")
	}
}

func TestDefaultSubscription_MultiBranchTier(t *testing.T) {
	maxBranches, maxUsers, features := DefaultSubscription(TierMultiBranch)

	if maxBranches != 10 {
		t.Errorf("multi_branch tier: maxBranches = %d, want 10", maxBranches)
	}
	if maxUsers != 50 {
		t.Errorf("multi_branch tier: maxUsers = %d, want 50", maxUsers)
	}
	if !features["branch_comparison"] {
		t.Error("multi_branch tier should have branch_comparison")
	}
	if !features["advanced_reports"] {
		t.Error("multi_branch tier should have advanced_reports")
	}
}

func timePtr(t time.Time) *time.Time {
	return &t
}
