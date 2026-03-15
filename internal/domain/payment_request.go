package domain

import (
	"time"

	"github.com/google/uuid"
)

type PaymentRequestType string

const (
	RequestNewSubscription PaymentRequestType = "new_subscription"
	RequestRenewal         PaymentRequestType = "renewal"
	RequestUpgrade         PaymentRequestType = "upgrade"
)

func (t PaymentRequestType) IsValid() bool {
	switch t {
	case RequestNewSubscription, RequestRenewal, RequestUpgrade:
		return true
	}
	return false
}

type PaymentRequestStatus string

const (
	PaymentPending   PaymentRequestStatus = "pending"
	PaymentPaid      PaymentRequestStatus = "paid"
	PaymentRejected  PaymentRequestStatus = "rejected"
	PaymentCancelled PaymentRequestStatus = "cancelled"
)

type PaymentRequest struct {
	ID                uuid.UUID            `json:"id"`
	TenantID          uuid.UUID            `json:"tenant_id"`
	SubscriptionID    *uuid.UUID           `json:"subscription_id"`
	RequestedTier     SubscriptionTier     `json:"requested_tier"`
	RequestType       PaymentRequestType   `json:"request_type"`
	Status            PaymentRequestStatus `json:"status"`
	Amount            float64              `json:"amount"`
	Currency          string               `json:"currency"`
	PaymentMethod     string               `json:"payment_method"`
	PaymentReference  string               `json:"payment_reference"`
	Notes             string               `json:"notes"`
	RequestedByUserID uuid.UUID            `json:"requested_by_user_id"`
	ReviewedByUserID  *uuid.UUID           `json:"reviewed_by_user_id"`
	ReviewNotes       string               `json:"review_notes"`
	CreatedAt         time.Time            `json:"created_at"`
	ReviewedAt        *time.Time           `json:"reviewed_at"`
	UpdatedAt         time.Time            `json:"updated_at"`
}
