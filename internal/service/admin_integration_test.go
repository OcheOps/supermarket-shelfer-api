//go:build integration

package service_test

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/supermarket-shelfer/shelfer-api/internal/domain"
	"github.com/supermarket-shelfer/shelfer-api/internal/platform/id"
	"github.com/supermarket-shelfer/shelfer-api/internal/platform/timeutil"
	"github.com/supermarket-shelfer/shelfer-api/internal/repository"
	"github.com/supermarket-shelfer/shelfer-api/internal/service"
	"github.com/supermarket-shelfer/shelfer-api/internal/testutil"
	"github.com/supermarket-shelfer/shelfer-api/internal/types"
)

func newAdminService() *service.AdminService {
	adminRepo := repository.NewAdminRepository(testDB.Pool)
	return service.NewAdminService(adminRepo, testLog)
}

// Test 1: Admin overview returns correct aggregates
func TestAdmin_Overview(t *testing.T) {
	ctx := context.Background()
	if err := testDB.TruncateAll(ctx); err != nil {
		t.Fatalf("truncate: %v", err)
	}

	// Seed two tenants
	_, err := testutil.SeedAll(ctx, testDB.Pool, 10)
	if err != nil {
		t.Fatalf("seed 1: %v", err)
	}
	seedSecondTenant(t)

	svc := newAdminService()
	overview, err := svc.GetOverview(ctx)
	if err != nil {
		t.Fatalf("GetOverview: %v", err)
	}

	if overview.TotalTenants != 2 {
		t.Errorf("total_tenants = %d, want 2", overview.TotalTenants)
	}
	if overview.ActiveSubscriptions != 2 {
		t.Errorf("active_subscriptions = %d, want 2", overview.ActiveSubscriptions)
	}
	if overview.TotalBranches != 2 {
		t.Errorf("total_branches = %d, want 2", overview.TotalBranches)
	}
	if overview.TotalUsers != 2 {
		t.Errorf("total_users = %d, want 2", overview.TotalUsers)
	}
	if overview.TotalDevices != 2 {
		t.Errorf("total_devices = %d, want 2", overview.TotalDevices)
	}
	if overview.RecentImports != 0 {
		t.Errorf("recent_imports = %d, want 0 (placeholder)", overview.RecentImports)
	}
}

// Test 2: Tenant list with pagination and filters
func TestAdmin_ListTenants(t *testing.T) {
	ctx := context.Background()
	if err := testDB.TruncateAll(ctx); err != nil {
		t.Fatalf("truncate: %v", err)
	}

	_, err := testutil.SeedAll(ctx, testDB.Pool, 0)
	if err != nil {
		t.Fatalf("seed: %v", err)
	}
	seedSecondTenant(t)

	svc := newAdminService()

	// Unfiltered
	tenants, total, err := svc.ListTenants(ctx, repository.TenantListFilter{}, defaultParams())
	if err != nil {
		t.Fatalf("ListTenants: %v", err)
	}
	if total != 2 {
		t.Errorf("total = %d, want 2", total)
	}
	if len(tenants) != 2 {
		t.Errorf("len = %d, want 2", len(tenants))
	}

	// Search
	tenants, total, err = svc.ListTenants(ctx, repository.TenantListFilter{Search: "Second"}, defaultParams())
	if err != nil {
		t.Fatalf("ListTenants search: %v", err)
	}
	if total != 1 {
		t.Errorf("search total = %d, want 1", total)
	}

	// Filter by tier
	tenants, total, err = svc.ListTenants(ctx, repository.TenantListFilter{Tier: "single"}, defaultParams())
	if err != nil {
		t.Fatalf("ListTenants tier: %v", err)
	}
	if total != 2 {
		t.Errorf("tier filter total = %d, want 2 (both are single)", total)
	}
	_ = tenants
}

// Test 3: Tenant detail
func TestAdmin_TenantDetail(t *testing.T) {
	ctx := context.Background()
	if err := testDB.TruncateAll(ctx); err != nil {
		t.Fatalf("truncate: %v", err)
	}

	seed, err := testutil.SeedAll(ctx, testDB.Pool, 50)
	if err != nil {
		t.Fatalf("seed: %v", err)
	}

	svc := newAdminService()
	detail, err := svc.GetTenantDetail(ctx, seed.TenantID)
	if err != nil {
		t.Fatalf("GetTenantDetail: %v", err)
	}

	if detail.Name != "Test Supermarket" {
		t.Errorf("name = %q", detail.Name)
	}
	if detail.BranchCount != 1 {
		t.Errorf("branch_count = %d, want 1", detail.BranchCount)
	}
	if detail.UserCount != 1 {
		t.Errorf("user_count = %d, want 1", detail.UserCount)
	}
	if detail.ProductCount != 1 {
		t.Errorf("product_count = %d, want 1", detail.ProductCount)
	}
	if detail.DeviceCount != 1 {
		t.Errorf("device_count = %d, want 1", detail.DeviceCount)
	}
	if detail.SubscriptionTier != "single" {
		t.Errorf("tier = %q, want 'single'", detail.SubscriptionTier)
	}
}

// Test 4: Device health derivation
func TestAdmin_DeviceHealth(t *testing.T) {
	ctx := context.Background()
	if err := testDB.TruncateAll(ctx); err != nil {
		t.Fatalf("truncate: %v", err)
	}

	seed, err := testutil.SeedAll(ctx, testDB.Pool, 0)
	if err != nil {
		t.Fatalf("seed: %v", err)
	}

	now := timeutil.Now()
	pool := testDB.Pool

	// Update the seeded device to be "healthy" (just seen)
	pool.Exec(ctx, `UPDATE devices SET last_seen_at = $1 WHERE id = $2`, now, seed.DeviceID)

	// Add a stale device (seen 2 hours ago)
	staleID := id.New()
	staleTime := now.Add(-2 * time.Hour)
	pool.Exec(ctx,
		`INSERT INTO devices (id, tenant_id, branch_id, device_code, app_version, last_seen_at, is_active, created_at, updated_at)
		 VALUES ($1,$2,$3,'POS-STALE','1.0.0',$4,true,$5,$6)`,
		staleID, seed.TenantID, seed.BranchID, staleTime, now, now,
	)

	// Add an offline device (seen 3 days ago)
	offlineID := id.New()
	offlineTime := now.Add(-72 * time.Hour)
	pool.Exec(ctx,
		`INSERT INTO devices (id, tenant_id, branch_id, device_code, app_version, last_seen_at, is_active, created_at, updated_at)
		 VALUES ($1,$2,$3,'POS-OFFLINE','1.0.0',$4,true,$5,$6)`,
		offlineID, seed.TenantID, seed.BranchID, offlineTime, now, now,
	)

	// Add a never-seen device
	neverID := id.New()
	pool.Exec(ctx,
		`INSERT INTO devices (id, tenant_id, branch_id, device_code, app_version, is_active, created_at, updated_at)
		 VALUES ($1,$2,$3,'POS-NEVER','1.0.0',true,$4,$5)`,
		neverID, seed.TenantID, seed.BranchID, now, now,
	)

	svc := newAdminService()
	devices, total, err := svc.ListDevices(ctx, repository.AdminDeviceFilter{}, defaultParams())
	if err != nil {
		t.Fatalf("ListDevices: %v", err)
	}

	if total != 4 {
		t.Errorf("total = %d, want 4", total)
	}

	healthMap := map[domain.DeviceHealth]int{}
	for _, d := range devices {
		healthMap[d.Health]++
	}

	if healthMap[domain.DeviceHealthy] != 1 {
		t.Errorf("healthy = %d, want 1", healthMap[domain.DeviceHealthy])
	}
	if healthMap[domain.DeviceStale] != 1 {
		t.Errorf("stale = %d, want 1", healthMap[domain.DeviceStale])
	}
	if healthMap[domain.DeviceOffline] != 1 {
		t.Errorf("offline = %d, want 1", healthMap[domain.DeviceOffline])
	}
	if healthMap[domain.DeviceNeverSeen] != 1 {
		t.Errorf("never_seen = %d, want 1", healthMap[domain.DeviceNeverSeen])
	}
}

// Test 5: Sync failures list
func TestAdmin_SyncFailures(t *testing.T) {
	ctx := context.Background()
	if err := testDB.TruncateAll(ctx); err != nil {
		t.Fatalf("truncate: %v", err)
	}

	seed, err := testutil.SeedAll(ctx, testDB.Pool, 0)
	if err != nil {
		t.Fatalf("seed: %v", err)
	}

	now := timeutil.Now()
	pool := testDB.Pool

	// Insert a failed sync event
	pool.Exec(ctx,
		`INSERT INTO sync_events (id, tenant_id, branch_id, device_id, event_id, event_type, status, error_message, received_at)
		 VALUES ($1,$2,$3,$4,'fail-evt-1','sale.created','failed','FK violation',$5)`,
		id.New(), seed.TenantID, seed.BranchID, seed.DeviceID, now,
	)
	// Insert a processed sync event (should not appear in default filter)
	pool.Exec(ctx,
		`INSERT INTO sync_events (id, tenant_id, branch_id, device_id, event_id, event_type, status, received_at, processed_at)
		 VALUES ($1,$2,$3,$4,'ok-evt-1','sale.created','processed',$5,$6)`,
		id.New(), seed.TenantID, seed.BranchID, seed.DeviceID, now, now,
	)

	svc := newAdminService()

	// Default filter = failed only
	events, total, err := svc.ListSyncEvents(ctx, repository.AdminSyncFilter{}, defaultParams())
	if err != nil {
		t.Fatalf("ListSyncEvents: %v", err)
	}
	if total != 1 {
		t.Errorf("total failed = %d, want 1", total)
	}
	if len(events) != 1 {
		t.Fatalf("events = %d, want 1", len(events))
	}
	if events[0].ErrorMessage != "FK violation" {
		t.Errorf("error_message = %q", events[0].ErrorMessage)
	}
	if events[0].TenantName != "Test Supermarket" {
		t.Errorf("tenant_name = %q", events[0].TenantName)
	}

	// Explicit status=processed filter
	events, total, err = svc.ListSyncEvents(ctx, repository.AdminSyncFilter{Status: "processed"}, defaultParams())
	if err != nil {
		t.Fatalf("ListSyncEvents processed: %v", err)
	}
	if total != 1 {
		t.Errorf("total processed = %d, want 1", total)
	}
}

// --- helpers ---

func defaultParams() types.PaginationParams {
	return types.PaginationParams{Page: 1, PerPage: 50}
}

func seedSecondTenant(t *testing.T) {
	t.Helper()
	ctx := context.Background()
	now := timeutil.Now()
	pool := testDB.Pool

	tenantID := id.New()
	branchID := id.New()
	deviceID := id.New()

	repository.NewTenantRepository(pool).Create(ctx, &domain.Tenant{
		ID: tenantID, Name: "Second Supermarket", CreatedAt: now, UpdatedAt: now,
	})

	features, _ := json.Marshal(map[string]bool{"whatsapp_summary": true})
	pool.Exec(ctx,
		`INSERT INTO subscriptions (id, tenant_id, tier, status, max_branches, max_users, features_json, created_at, updated_at)
		 VALUES ($1, $2, 'single', 'active', 1, 5, $3, $4, $5)`,
		id.New(), tenantID, features, now, now,
	)

	repository.NewUserRepository(pool).Create(ctx, &domain.User{
		ID: id.New(), TenantID: tenantID, Name: "Owner 2", Email: "owner2@test.com",
		PasswordHash: "$2a$12$fakehash", Role: domain.RoleOwner, IsActive: true,
		CreatedAt: now, UpdatedAt: now,
	})

	repository.NewBranchRepository(pool).Create(ctx, &domain.Branch{
		ID: branchID, TenantID: tenantID, Name: "Branch 2", Code: "B002",
		Address: "456 Test Ave", IsActive: true, CreatedAt: now, UpdatedAt: now,
	})

	repository.NewDeviceRepository(pool).Create(ctx, &domain.Device{
		ID: deviceID, TenantID: tenantID, BranchID: branchID,
		DeviceCode: "POS-002", AppVersion: "1.0.0", IsActive: true,
		CreatedAt: now, UpdatedAt: now,
	})
}
