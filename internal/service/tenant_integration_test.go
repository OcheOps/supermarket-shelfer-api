//go:build integration

package service_test

import (
	"context"
	"testing"

	"github.com/supermarket-shelfer/shelfer-api/internal/domain"
	"github.com/supermarket-shelfer/shelfer-api/internal/platform/db"
	"github.com/supermarket-shelfer/shelfer-api/internal/repository"
	"github.com/supermarket-shelfer/shelfer-api/internal/service"
	"github.com/supermarket-shelfer/shelfer-api/internal/testutil"
)

func TestTenantCreate_Transactional_HappyPath(t *testing.T) {
	ctx := context.Background()

	if err := testDB.TruncateAll(ctx); err != nil {
		t.Fatalf("truncate: %v", err)
	}

	txm := db.NewTxManager(testDB.Pool)
	auditRepo := repository.NewAuditRepository(testDB.Pool)
	auditSvc := service.NewAuditService(auditRepo, testLog)
	tenantSvc := service.NewTenantService(
		repository.NewTenantRepository(testDB.Pool),
		repository.NewSubscriptionRepository(testDB.Pool),
		repository.NewUserRepository(testDB.Pool),
		auditSvc, txm, testLog,
	)

	resp, err := tenantSvc.Create(ctx, service.CreateTenantRequest{
		Name:          "Test Market",
		OwnerName:     "John Owner",
		OwnerEmail:    "john@testmarket.com",
		OwnerPassword: "securepassword123",
		Tier:          domain.TierSingle,
	})
	if err != nil {
		t.Fatalf("Create: %v", err)
	}

	if resp.Tenant.Name != "Test Market" {
		t.Errorf("tenant name = %q, want 'Test Market'", resp.Tenant.Name)
	}
	if resp.Subscription.Tier != domain.TierSingle {
		t.Errorf("tier = %q, want 'single'", resp.Subscription.Tier)
	}
	if resp.Owner.Email != "john@testmarket.com" {
		t.Errorf("owner email = %q, want 'john@testmarket.com'", resp.Owner.Email)
	}

	// Verify all 3 rows exist
	tenants, _ := testutil.CountRows(ctx, testDB.Pool, "tenants")
	subs, _ := testutil.CountRows(ctx, testDB.Pool, "subscriptions")
	users, _ := testutil.CountRows(ctx, testDB.Pool, "users")
	audits, _ := testutil.CountRows(ctx, testDB.Pool, "audit_logs")

	if tenants != 1 {
		t.Errorf("tenants = %d, want 1", tenants)
	}
	if subs != 1 {
		t.Errorf("subscriptions = %d, want 1", subs)
	}
	if users != 1 {
		t.Errorf("users = %d, want 1", users)
	}
	if audits != 1 {
		t.Errorf("audit_logs = %d, want 1", audits)
	}
}

func TestTenantCreate_RollbackOnDuplicateEmail(t *testing.T) {
	ctx := context.Background()

	if err := testDB.TruncateAll(ctx); err != nil {
		t.Fatalf("truncate: %v", err)
	}

	txm := db.NewTxManager(testDB.Pool)
	auditRepo := repository.NewAuditRepository(testDB.Pool)
	auditSvc := service.NewAuditService(auditRepo, testLog)
	tenantSvc := service.NewTenantService(
		repository.NewTenantRepository(testDB.Pool),
		repository.NewSubscriptionRepository(testDB.Pool),
		repository.NewUserRepository(testDB.Pool),
		auditSvc, txm, testLog,
	)

	// First creation succeeds
	_, err := tenantSvc.Create(ctx, service.CreateTenantRequest{
		Name: "First Market", OwnerName: "Owner", OwnerEmail: "dup@test.com",
		OwnerPassword: "password123", Tier: domain.TierSingle,
	})
	if err != nil {
		t.Fatalf("first Create: %v", err)
	}

	// Second creation with same email should fail and rollback
	_, err = tenantSvc.Create(ctx, service.CreateTenantRequest{
		Name: "Second Market", OwnerName: "Owner2", OwnerEmail: "dup@test.com",
		OwnerPassword: "password456", Tier: domain.TierSingle,
	})
	if err == nil {
		t.Fatal("second Create should fail due to duplicate email")
	}

	// Verify only 1 of each exists (second tenant+sub rolled back)
	tenants, _ := testutil.CountRows(ctx, testDB.Pool, "tenants")
	subs, _ := testutil.CountRows(ctx, testDB.Pool, "subscriptions")
	users, _ := testutil.CountRows(ctx, testDB.Pool, "users")

	if tenants != 1 {
		t.Errorf("tenants = %d after rollback, want 1", tenants)
	}
	if subs != 1 {
		t.Errorf("subscriptions = %d after rollback, want 1", subs)
	}
	if users != 1 {
		t.Errorf("users = %d after rollback, want 1", users)
	}
}
