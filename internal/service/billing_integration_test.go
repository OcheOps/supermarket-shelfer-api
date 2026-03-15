//go:build integration

package service_test

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/supermarket-shelfer/shelfer-api/internal/domain"
	"github.com/supermarket-shelfer/shelfer-api/internal/platform/db"
	"github.com/supermarket-shelfer/shelfer-api/internal/platform/id"
	"github.com/supermarket-shelfer/shelfer-api/internal/platform/timeutil"
	"github.com/supermarket-shelfer/shelfer-api/internal/repository"
	"github.com/supermarket-shelfer/shelfer-api/internal/service"
	"github.com/supermarket-shelfer/shelfer-api/internal/testutil"
	"github.com/supermarket-shelfer/shelfer-api/internal/types"
)

func newBillingService() *service.BillingService {
	txm := db.NewTxManager(testDB.Pool)
	paymentRepo := repository.NewPaymentRequestRepository(testDB.Pool)
	subRepo := repository.NewSubscriptionRepository(testDB.Pool)
	auditRepo := repository.NewAuditRepository(testDB.Pool)
	auditSvc := service.NewAuditService(auditRepo, testLog)
	return service.NewBillingService(paymentRepo, subRepo, auditSvc, txm, testLog)
}

func seedSuperAdmin(t *testing.T, tenantID uuid.UUID) uuid.UUID {
	t.Helper()
	ctx := context.Background()
	now := timeutil.Now()
	adminID := id.New()
	userRepo := repository.NewUserRepository(testDB.Pool)
	if err := userRepo.Create(ctx, &domain.User{
		ID: adminID, TenantID: tenantID, Name: "Super Admin", Email: "admin-" + adminID.String()[:8] + "@test.com",
		PasswordHash: "$2a$12$fakehash", Role: domain.RoleSuperAdmin, IsActive: true,
		CreatedAt: now, UpdatedAt: now,
	}); err != nil {
		t.Fatalf("seed super admin: %v", err)
	}
	return adminID
}

// Test 1: Owner creates payment request successfully
func TestBilling_CreateRequest_HappyPath(t *testing.T) {
	ctx := context.Background()
	if err := testDB.TruncateAll(ctx); err != nil {
		t.Fatalf("truncate: %v", err)
	}

	seed, err := testutil.SeedAll(ctx, testDB.Pool, 0)
	if err != nil {
		t.Fatalf("seed: %v", err)
	}

	svc := newBillingService()

	pr, err := svc.CreateRequest(ctx, service.CreatePaymentRequestInput{
		TenantID:      seed.TenantID,
		ActorID:       seed.OwnerID,
		RequestedTier: domain.TierMultiBranch,
		RequestType:   domain.RequestUpgrade,
		PaymentMethod: "bank_transfer",
		PaymentRef:    "TRF-12345",
		Notes:         "Upgrading to multi-branch",
	})
	if err != nil {
		t.Fatalf("CreateRequest: %v", err)
	}

	if pr.Status != domain.PaymentPending {
		t.Errorf("status = %q, want 'pending'", pr.Status)
	}
	if pr.Amount != service.TierPricing[domain.TierMultiBranch] {
		t.Errorf("amount = %.2f, want %.2f", pr.Amount, service.TierPricing[domain.TierMultiBranch])
	}
	if pr.TenantID != seed.TenantID {
		t.Errorf("tenant_id mismatch")
	}
	if pr.RequestedByUserID != seed.OwnerID {
		t.Errorf("requested_by mismatch")
	}

	// Verify audit log written
	auditCount, _ := testutil.CountRows(ctx, testDB.Pool, "audit_logs")
	if auditCount != 1 {
		t.Errorf("audit_logs = %d, want 1", auditCount)
	}
}

// Test 2: Duplicate pending request blocked
func TestBilling_CreateRequest_DuplicatePendingBlocked(t *testing.T) {
	ctx := context.Background()
	if err := testDB.TruncateAll(ctx); err != nil {
		t.Fatalf("truncate: %v", err)
	}

	seed, err := testutil.SeedAll(ctx, testDB.Pool, 0)
	if err != nil {
		t.Fatalf("seed: %v", err)
	}

	svc := newBillingService()

	input := service.CreatePaymentRequestInput{
		TenantID:      seed.TenantID,
		ActorID:       seed.OwnerID,
		RequestedTier: domain.TierSingle,
		RequestType:   domain.RequestRenewal,
		PaymentMethod: "bank_transfer",
	}

	// First request succeeds
	_, err = svc.CreateRequest(ctx, input)
	if err != nil {
		t.Fatalf("first CreateRequest: %v", err)
	}

	// Second request with same type should fail
	_, err = svc.CreateRequest(ctx, input)
	if err == nil {
		t.Fatal("second CreateRequest should fail")
	}
	if !isErr(err, types.ErrPaymentRequestPending) {
		t.Errorf("expected ErrPaymentRequestPending, got: %v", err)
	}

	// Verify only 1 payment request exists
	count, _ := testutil.CountRows(ctx, testDB.Pool, "payment_requests")
	if count != 1 {
		t.Errorf("payment_requests = %d, want 1", count)
	}
}

// Test 3: Superadmin mark-paid flow
func TestBilling_MarkPaid_Transactional(t *testing.T) {
	ctx := context.Background()
	if err := testDB.TruncateAll(ctx); err != nil {
		t.Fatalf("truncate: %v", err)
	}

	seed, err := testutil.SeedAll(ctx, testDB.Pool, 0)
	if err != nil {
		t.Fatalf("seed: %v", err)
	}

	svc := newBillingService()
	adminID := seedSuperAdmin(t, seed.TenantID)

	// Create a pending request
	pr, err := svc.CreateRequest(ctx, service.CreatePaymentRequestInput{
		TenantID:      seed.TenantID,
		ActorID:       seed.OwnerID,
		RequestedTier: domain.TierMultiBranch,
		RequestType:   domain.RequestUpgrade,
		PaymentMethod: "bank_transfer",
	})
	if err != nil {
		t.Fatalf("CreateRequest: %v", err)
	}

	// Mark paid
	paid, err := svc.MarkPaid(ctx, service.MarkPaidInput{
		RequestID:   pr.ID,
		ReviewerID:  adminID,
		PaymentRef:  "BANK-CONFIRMED-456",
		ReviewNotes: "Payment confirmed via bank statement",
	})
	if err != nil {
		t.Fatalf("MarkPaid: %v", err)
	}

	if paid.Status != domain.PaymentPaid {
		t.Errorf("request status = %q, want 'paid'", paid.Status)
	}
	if paid.ReviewedByUserID == nil || *paid.ReviewedByUserID != adminID {
		t.Errorf("reviewer mismatch")
	}
	if paid.ReviewedAt == nil {
		t.Error("reviewed_at should be set")
	}
	if paid.PaymentReference != "BANK-CONFIRMED-456" {
		t.Errorf("payment_reference = %q, want 'BANK-CONFIRMED-456'", paid.PaymentReference)
	}

	// Verify subscription was updated
	subRepo := repository.NewSubscriptionRepository(testDB.Pool)
	sub, err := subRepo.GetByTenantID(ctx, seed.TenantID)
	if err != nil {
		t.Fatalf("get subscription: %v", err)
	}
	if sub.Tier != domain.TierMultiBranch {
		t.Errorf("subscription tier = %q, want 'multi_branch'", sub.Tier)
	}
	if sub.Status != domain.SubscriptionActive {
		t.Errorf("subscription status = %q, want 'active'", sub.Status)
	}
	if sub.ExpiresAt == nil {
		t.Error("subscription expires_at should be set")
	}
	if sub.MaxBranches != 10 {
		t.Errorf("max_branches = %d, want 10", sub.MaxBranches)
	}

	// Verify audit logs: 1 for create + 2 for mark-paid (request + subscription)
	auditCount, _ := testutil.CountRows(ctx, testDB.Pool, "audit_logs")
	if auditCount != 3 {
		t.Errorf("audit_logs = %d, want 3", auditCount)
	}
}

// Test 4: Reject flow
func TestBilling_Reject(t *testing.T) {
	ctx := context.Background()
	if err := testDB.TruncateAll(ctx); err != nil {
		t.Fatalf("truncate: %v", err)
	}

	seed, err := testutil.SeedAll(ctx, testDB.Pool, 0)
	if err != nil {
		t.Fatalf("seed: %v", err)
	}

	svc := newBillingService()
	adminID := seedSuperAdmin(t, seed.TenantID)

	pr, _ := svc.CreateRequest(ctx, service.CreatePaymentRequestInput{
		TenantID:      seed.TenantID,
		ActorID:       seed.OwnerID,
		RequestedTier: domain.TierMultiBranch,
		RequestType:   domain.RequestNewSubscription,
		PaymentMethod: "bank_transfer",
	})

	rejected, err := svc.Reject(ctx, service.RejectInput{
		RequestID:   pr.ID,
		ReviewerID:  adminID,
		ReviewNotes: "No payment found",
	})
	if err != nil {
		t.Fatalf("Reject: %v", err)
	}

	if rejected.Status != domain.PaymentRejected {
		t.Errorf("status = %q, want 'rejected'", rejected.Status)
	}
	if rejected.ReviewNotes != "No payment found" {
		t.Errorf("review_notes = %q", rejected.ReviewNotes)
	}

	// Subscription should NOT have changed (still single/active from seed)
	subRepo := repository.NewSubscriptionRepository(testDB.Pool)
	sub, _ := subRepo.GetByTenantID(ctx, seed.TenantID)
	if sub.Tier != domain.TierSingle {
		t.Errorf("subscription tier = %q, should still be 'single'", sub.Tier)
	}
}

// Test 5: Cannot mark-paid a non-pending request
func TestBilling_MarkPaid_NonPending_Blocked(t *testing.T) {
	ctx := context.Background()
	if err := testDB.TruncateAll(ctx); err != nil {
		t.Fatalf("truncate: %v", err)
	}

	seed, err := testutil.SeedAll(ctx, testDB.Pool, 0)
	if err != nil {
		t.Fatalf("seed: %v", err)
	}

	svc := newBillingService()
	adminID := seedSuperAdmin(t, seed.TenantID)

	pr, _ := svc.CreateRequest(ctx, service.CreatePaymentRequestInput{
		TenantID:      seed.TenantID,
		ActorID:       seed.OwnerID,
		RequestedTier: domain.TierSingle,
		RequestType:   domain.RequestRenewal,
		PaymentMethod: "manual",
	})

	// Reject it first
	svc.Reject(ctx, service.RejectInput{RequestID: pr.ID, ReviewerID: adminID, ReviewNotes: "nope"})

	// Now try to mark-paid - should fail
	_, err = svc.MarkPaid(ctx, service.MarkPaidInput{RequestID: pr.ID, ReviewerID: adminID})
	if err == nil {
		t.Fatal("MarkPaid on rejected request should fail")
	}
	if !isErr(err, types.ErrBillingActionBlocked) {
		t.Errorf("expected ErrBillingActionBlocked, got: %v", err)
	}
}

// Test 6: Tenant scoping - owner can only see own requests
func TestBilling_TenantScoping(t *testing.T) {
	ctx := context.Background()
	if err := testDB.TruncateAll(ctx); err != nil {
		t.Fatalf("truncate: %v", err)
	}

	seed, err := testutil.SeedAll(ctx, testDB.Pool, 0)
	if err != nil {
		t.Fatalf("seed: %v", err)
	}

	svc := newBillingService()

	pr, _ := svc.CreateRequest(ctx, service.CreatePaymentRequestInput{
		TenantID:      seed.TenantID,
		ActorID:       seed.OwnerID,
		RequestedTier: domain.TierSingle,
		RequestType:   domain.RequestRenewal,
		PaymentMethod: "bank_transfer",
	})

	// Can find with correct tenant
	found, err := svc.GetRequestForTenant(ctx, seed.TenantID, pr.ID)
	if err != nil {
		t.Fatalf("GetRequestForTenant: %v", err)
	}
	if found.ID != pr.ID {
		t.Error("should find the request")
	}

	// Cannot find with wrong tenant
	otherTenant := uuid.New()
	_, err = svc.GetRequestForTenant(ctx, otherTenant, pr.ID)
	if !isErr(err, types.ErrNotFound) {
		t.Errorf("expected ErrNotFound for wrong tenant, got: %v", err)
	}
}

func isErr(err, target error) bool {
	if err == nil {
		return false
	}
	return err.Error() == target.Error() || err == target
}
