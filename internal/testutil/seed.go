package testutil

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/supermarket-shelfer/shelfer-api/internal/domain"
	"github.com/supermarket-shelfer/shelfer-api/internal/platform/id"
	"github.com/supermarket-shelfer/shelfer-api/internal/platform/timeutil"
	"github.com/supermarket-shelfer/shelfer-api/internal/repository"
)

// SeedData holds IDs of seeded test entities for easy reference.
type SeedData struct {
	TenantID       uuid.UUID
	SubscriptionID uuid.UUID
	OwnerID        uuid.UUID
	BranchID       uuid.UUID
	DeviceID       uuid.UUID
	ProductID      uuid.UUID
}

// SeedAll creates a complete test tenant environment:
// tenant, subscription, owner user, branch, device, product, and initial inventory.
func SeedAll(ctx context.Context, pool *pgxpool.Pool, initialStock int) (*SeedData, error) {
	now := timeutil.Now()

	tenantID := id.New()
	subID := id.New()
	ownerID := id.New()
	branchID := id.New()
	deviceID := id.New()
	productID := id.New()

	tenantRepo := repository.NewTenantRepository(pool)
	subRepo := repository.NewSubscriptionRepository(pool)
	userRepo := repository.NewUserRepository(pool)
	branchRepo := repository.NewBranchRepository(pool)
	deviceRepo := repository.NewDeviceRepository(pool)
	productRepo := repository.NewProductRepository(pool)
	invRepo := repository.NewInventoryRepository(pool)

	// Tenant
	if err := tenantRepo.Create(ctx, &domain.Tenant{
		ID: tenantID, Name: "Test Supermarket", CreatedAt: now, UpdatedAt: now,
	}); err != nil {
		return nil, fmt.Errorf("seed tenant: %w", err)
	}

	// Subscription
	features, _ := json.Marshal(map[string]bool{"whatsapp_summary": true})
	if _, err := pool.Exec(ctx,
		`INSERT INTO subscriptions (id, tenant_id, tier, status, max_branches, max_users, features_json, created_at, updated_at)
		 VALUES ($1, $2, 'single', 'active', 1, 5, $3, $4, $5)`,
		subID, tenantID, features, now, now,
	); err != nil {
		return nil, fmt.Errorf("seed subscription: %w", err)
	}
	_ = subRepo

	// Owner user
	if err := userRepo.Create(ctx, &domain.User{
		ID: ownerID, TenantID: tenantID, Name: "Test Owner", Email: "owner@test.com",
		PasswordHash: "$2a$12$fakehash", Role: domain.RoleOwner, IsActive: true,
		CreatedAt: now, UpdatedAt: now,
	}); err != nil {
		return nil, fmt.Errorf("seed owner: %w", err)
	}

	// Branch
	if err := branchRepo.Create(ctx, &domain.Branch{
		ID: branchID, TenantID: tenantID, Name: "Main Branch", Code: "MAIN",
		Address: "123 Test St", IsActive: true, CreatedAt: now, UpdatedAt: now,
	}); err != nil {
		return nil, fmt.Errorf("seed branch: %w", err)
	}

	// Device
	if err := deviceRepo.Create(ctx, &domain.Device{
		ID: deviceID, TenantID: tenantID, BranchID: branchID,
		DeviceCode: "POS-001", AppVersion: "1.0.0", IsActive: true,
		CreatedAt: now, UpdatedAt: now,
	}); err != nil {
		return nil, fmt.Errorf("seed device: %w", err)
	}

	// Product
	if err := productRepo.Create(ctx, &domain.Product{
		ID: productID, TenantID: tenantID, SKU: "RICE-5KG", Barcode: "1234567890",
		Name: "Rice 5kg", Category: "Grains", BasePrice: 2500, CostPrice: 2000,
		ReorderLevel: 10, IsActive: true, CreatedAt: now, UpdatedAt: now,
	}); err != nil {
		return nil, fmt.Errorf("seed product: %w", err)
	}

	// Initial inventory
	if initialStock > 0 {
		if _, err := invRepo.UpsertQuantityLocked(ctx, tenantID, branchID, productID, initialStock); err != nil {
			return nil, fmt.Errorf("seed inventory: %w", err)
		}
	}

	return &SeedData{
		TenantID:       tenantID,
		SubscriptionID: subID,
		OwnerID:        ownerID,
		BranchID:       branchID,
		DeviceID:       deviceID,
		ProductID:      productID,
	}, nil
}

// CountRows returns the number of rows in a table, optionally filtered.
func CountRows(ctx context.Context, pool *pgxpool.Pool, table string) (int, error) {
	var count int
	err := pool.QueryRow(ctx, fmt.Sprintf("SELECT COUNT(*) FROM %s", table)).Scan(&count)
	return count, err
}

// GetInventoryQuantity returns the current quantity_on_hand for a branch/product pair.
func GetInventoryQuantity(ctx context.Context, pool *pgxpool.Pool, branchID, productID uuid.UUID) (int, error) {
	var qty int
	err := pool.QueryRow(ctx,
		`SELECT quantity_on_hand FROM branch_inventory WHERE branch_id = $1 AND product_id = $2`,
		branchID, productID,
	).Scan(&qty)
	return qty, err
}

// GetSyncEventStatus returns the status of a sync event by its client event_id.
func GetSyncEventStatus(ctx context.Context, pool *pgxpool.Pool, tenantID, deviceID uuid.UUID, eventID string) (string, error) {
	var status string
	err := pool.QueryRow(ctx,
		`SELECT status FROM sync_events WHERE tenant_id = $1 AND device_id = $2 AND event_id = $3`,
		tenantID, deviceID, eventID,
	).Scan(&status)
	return status, err
}
