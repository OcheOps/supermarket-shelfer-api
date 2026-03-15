package types

import "errors"

// Sentinel errors used across the application.
var (
	ErrNotFound          = errors.New("resource not found")
	ErrConflict          = errors.New("resource already exists")
	ErrUnauthorized      = errors.New("unauthorized")
	ErrForbidden         = errors.New("forbidden")
	ErrInvalidInput      = errors.New("invalid input")
	ErrSubscriptionLimit = errors.New("subscription limit reached")
	ErrDuplicateEvent    = errors.New("duplicate event")

	// Billing errors
	ErrPaymentRequestPending = errors.New("payment request already pending")
	ErrInvalidRequestType    = errors.New("invalid request type")
	ErrInvalidRequestedTier  = errors.New("invalid requested tier")
	ErrBillingActionBlocked  = errors.New("billing action not allowed")
)

// ErrorCode is a machine-readable error identifier for API consumers.
type ErrorCode string

const (
	CodeBadRequest              ErrorCode = "bad_request"
	CodeValidationFailed        ErrorCode = "validation_failed"
	CodeUnauthorized            ErrorCode = "unauthorized"
	CodeForbidden               ErrorCode = "forbidden"
	CodeNotFound                ErrorCode = "not_found"
	CodeConflict                ErrorCode = "conflict"
	CodeInternalError           ErrorCode = "internal_error"
	CodeSubscriptionBranchLimit ErrorCode = "subscription_branch_limit_reached"
	CodeSubscriptionUserLimit   ErrorCode = "subscription_user_limit_reached"
	CodeSubscriptionInactive    ErrorCode = "subscription_inactive"
	CodeDuplicateEvent          ErrorCode = "duplicate_event"
	CodeInvalidSyncPayload      ErrorCode = "invalid_sync_payload"
	CodeRateLimited             ErrorCode = "rate_limited"
	CodeServiceUnavailable      ErrorCode = "service_unavailable"

	// Billing
	CodePaymentRequestPending ErrorCode = "payment_request_already_pending"
	CodeInvalidRequestType    ErrorCode = "invalid_request_type"
	CodeInvalidRequestedTier  ErrorCode = "invalid_requested_tier"
	CodeBillingActionBlocked  ErrorCode = "billing_action_not_allowed"
)

// ValidationError carries field-level validation details.
type ValidationError struct {
	Field   string `json:"field"`
	Message string `json:"message"`
}

type ValidationErrors []ValidationError

func (ve ValidationErrors) Error() string {
	if len(ve) == 0 {
		return "validation failed"
	}
	return "validation failed: " + ve[0].Field + " " + ve[0].Message
}
