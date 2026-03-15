//go:build integration

package service_test

import (
	"context"
	"testing"

	"github.com/supermarket-shelfer/shelfer-api/internal/domain"
	"github.com/supermarket-shelfer/shelfer-api/internal/platform/id"
	"github.com/supermarket-shelfer/shelfer-api/internal/platform/timeutil"
	"github.com/supermarket-shelfer/shelfer-api/internal/repository"
	"github.com/supermarket-shelfer/shelfer-api/internal/service"
	"github.com/supermarket-shelfer/shelfer-api/internal/testutil"
)

func newOnboardingService() *service.OnboardingService {
	onboardingRepo := repository.NewOnboardingRepository(testDB.Pool)
	auditRepo := repository.NewAuditRepository(testDB.Pool)
	auditSvc := service.NewAuditService(auditRepo, testLog)
	return service.NewOnboardingService(onboardingRepo, auditSvc, testLog)
}

// Test 1: Business profile create/update
func TestOnboarding_BusinessProfile(t *testing.T) {
	ctx := context.Background()
	if err := testDB.TruncateAll(ctx); err != nil {
		t.Fatalf("truncate: %v", err)
	}

	seed, err := testutil.SeedAll(ctx, testDB.Pool, 0)
	if err != nil {
		t.Fatalf("seed: %v", err)
	}

	svc := newOnboardingService()

	// Create
	bp, err := svc.UpdateBusinessProfile(ctx, service.UpdateBusinessProfileInput{
		TenantID:     seed.TenantID,
		ActorID:      seed.OwnerID,
		BusinessName: "My Supermarket",
		Phone:        "+234123456789",
		Country:      "Nigeria",
		City:         "Lagos",
	})
	if err != nil {
		t.Fatalf("create profile: %v", err)
	}
	if bp.BusinessName != "My Supermarket" {
		t.Errorf("name = %q", bp.BusinessName)
	}
	if bp.Currency != "NGN" {
		t.Errorf("currency = %q, want NGN", bp.Currency)
	}

	// Update
	bp2, err := svc.UpdateBusinessProfile(ctx, service.UpdateBusinessProfileInput{
		TenantID:     seed.TenantID,
		ActorID:      seed.OwnerID,
		BusinessName: "Updated Supermarket",
		City:         "Abuja",
	})
	if err != nil {
		t.Fatalf("update profile: %v", err)
	}
	if bp2.BusinessName != "Updated Supermarket" {
		t.Errorf("name after update = %q", bp2.BusinessName)
	}

	// Verify in summary
	summary, _ := svc.GetSummary(ctx, seed.TenantID)
	if summary.BusinessProfile == nil {
		t.Fatal("business profile should exist in summary")
	}
	if !summary.Readiness.HasBusinessProfile {
		t.Error("readiness.has_business_profile should be true")
	}
}

// Test 2: Empty tenant -> not_started
func TestOnboarding_Recalculate_EmptyTenant(t *testing.T) {
	ctx := context.Background()
	if err := testDB.TruncateAll(ctx); err != nil {
		t.Fatalf("truncate: %v", err)
	}

	// Create a bare tenant with subscription and owner but nothing else
	now := timeutil.Now()
	tenantID := id.New()
	ownerID := id.New()
	pool := testDB.Pool

	repository.NewTenantRepository(pool).Create(ctx, &domain.Tenant{
		ID: tenantID, Name: "Empty Tenant", CreatedAt: now, UpdatedAt: now,
	})
	pool.Exec(ctx,
		`INSERT INTO subscriptions (id, tenant_id, tier, status, max_branches, max_users, features_json, created_at, updated_at)
		 VALUES ($1, $2, 'single', 'active', 1, 5, '{}', $3, $4)`,
		id.New(), tenantID, now, now,
	)
	repository.NewUserRepository(pool).Create(ctx, &domain.User{
		ID: ownerID, TenantID: tenantID, Name: "Owner", Email: "empty@test.com",
		PasswordHash: "$2a$12$fake", Role: domain.RoleOwner, IsActive: true,
		CreatedAt: now, UpdatedAt: now,
	})

	svc := newOnboardingService()
	summary, err := svc.Recalculate(ctx, tenantID)
	if err != nil {
		t.Fatalf("Recalculate: %v", err)
	}

	if summary.State.Status != domain.OnboardingNotStarted {
		t.Errorf("status = %q, want not_started", summary.State.Status)
	}
	if summary.State.ProgressPercent != 0 {
		t.Errorf("progress = %d, want 0", summary.State.ProgressPercent)
	}
}

// Test 3: After adding branch only -> in_progress
func TestOnboarding_Recalculate_InProgress(t *testing.T) {
	ctx := context.Background()
	if err := testDB.TruncateAll(ctx); err != nil {
		t.Fatalf("truncate: %v", err)
	}

	seed, err := testutil.SeedAll(ctx, testDB.Pool, 0) // has branch but no stock, no cashier, no device initially
	if err != nil {
		t.Fatalf("seed: %v", err)
	}
	// SeedAll creates: tenant, subscription, owner (not cashier), branch, device, product
	// So branch=1, product=1, device=1 are set, but no cashier, no opening stock

	svc := newOnboardingService()
	summary, err := svc.Recalculate(ctx, seed.TenantID)
	if err != nil {
		t.Fatalf("Recalculate: %v", err)
	}

	if summary.State.Status != domain.OnboardingInProgress {
		t.Errorf("status = %q, want in_progress", summary.State.Status)
	}
	// 3 of 5 required items completed: add_branch, add_products, register_device
	// Missing: opening_stock, add_cashier
	if summary.State.ProgressPercent != 60 { // 3/5 = 60%
		t.Errorf("progress = %d, want 60", summary.State.ProgressPercent)
	}
	if summary.Readiness.IsReadyForDesktop {
		t.Error("should not be ready for desktop without cashier and stock")
	}
}

// Test 4: All required items completed -> completed
func TestOnboarding_Recalculate_Completed(t *testing.T) {
	ctx := context.Background()
	if err := testDB.TruncateAll(ctx); err != nil {
		t.Fatalf("truncate: %v", err)
	}

	seed, err := testutil.SeedAll(ctx, testDB.Pool, 50) // has opening stock
	if err != nil {
		t.Fatalf("seed: %v", err)
	}

	// Add a cashier
	now := timeutil.Now()
	repository.NewUserRepository(testDB.Pool).Create(ctx, &domain.User{
		ID: id.New(), TenantID: seed.TenantID, Name: "Cashier", Email: "cashier-onb@test.com",
		PasswordHash: "$2a$12$fake", Role: domain.RoleCashier, IsActive: true,
		CreatedAt: now, UpdatedAt: now,
	})

	svc := newOnboardingService()
	summary, err := svc.Recalculate(ctx, seed.TenantID)
	if err != nil {
		t.Fatalf("Recalculate: %v", err)
	}

	if summary.State.Status != domain.OnboardingCompleted {
		t.Errorf("status = %q, want completed", summary.State.Status)
	}
	if summary.State.ProgressPercent != 100 {
		t.Errorf("progress = %d, want 100", summary.State.ProgressPercent)
	}
	if summary.State.CompletedAt == nil {
		t.Error("completed_at should be set")
	}
	if !summary.Readiness.IsReadyForDesktop {
		t.Error("should be ready for desktop")
	}
	if !summary.Readiness.IsReadyForReporting {
		t.Error("should be ready for reporting")
	}
}

// Test 5: Opening stock detection
func TestOnboarding_OpeningStockDetection(t *testing.T) {
	ctx := context.Background()
	if err := testDB.TruncateAll(ctx); err != nil {
		t.Fatalf("truncate: %v", err)
	}

	// Seed without stock
	seed, err := testutil.SeedAll(ctx, testDB.Pool, 0)
	if err != nil {
		t.Fatalf("seed: %v", err)
	}

	svc := newOnboardingService()
	s1, _ := svc.Recalculate(ctx, seed.TenantID)

	// Find opening_stock item
	for _, item := range s1.Checklist {
		if item.ItemKey == domain.ItemOpeningStock {
			if item.Status != domain.ChecklistPending {
				t.Errorf("opening_stock without stock = %q, want pending", item.Status)
			}
		}
	}

	// Add stock
	invRepo := repository.NewInventoryRepository(testDB.Pool)
	invRepo.UpsertQuantityLocked(ctx, seed.TenantID, seed.BranchID, seed.ProductID, 100)

	s2, _ := svc.Recalculate(ctx, seed.TenantID)
	for _, item := range s2.Checklist {
		if item.ItemKey == domain.ItemOpeningStock {
			if item.Status != domain.ChecklistCompleted {
				t.Errorf("opening_stock with stock = %q, want completed", item.Status)
			}
		}
	}
}

// Test 6: Admin onboarding summary
func TestOnboarding_AdminSummary(t *testing.T) {
	ctx := context.Background()
	if err := testDB.TruncateAll(ctx); err != nil {
		t.Fatalf("truncate: %v", err)
	}

	// Seed tenant 1 and recalculate (will be in_progress)
	seed1, _ := testutil.SeedAll(ctx, testDB.Pool, 0)
	svc := newOnboardingService()
	svc.Recalculate(ctx, seed1.TenantID)

	// Seed tenant 2 (no recalculation = not_started)
	seedSecondTenant(t)

	summary, err := svc.GetAdminSummary(ctx)
	if err != nil {
		t.Fatalf("GetAdminSummary: %v", err)
	}

	// Tenant 1 is in_progress, tenant 2 has no onboarding state (counted as not_started)
	if summary.InProgress != 1 {
		t.Errorf("in_progress = %d, want 1", summary.InProgress)
	}
	// not_started = tenants without state row + those with 'not_started' status
	if summary.NotStarted < 1 {
		t.Errorf("not_started = %d, want >= 1", summary.NotStarted)
	}
}
