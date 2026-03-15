//go:build integration

package service_test

import (
	"context"
	"log/slog"
	"os"
	"sync"
	"testing"

	"github.com/supermarket-shelfer/shelfer-api/internal/platform/db"
	"github.com/supermarket-shelfer/shelfer-api/internal/repository"
	"github.com/supermarket-shelfer/shelfer-api/internal/service"
	"github.com/supermarket-shelfer/shelfer-api/internal/testutil"
)

func newInventoryService() *service.InventoryService {
	log := slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelWarn}))
	txm := db.NewTxManager(testDB.Pool)
	invRepo := repository.NewInventoryRepository(testDB.Pool)
	auditRepo := repository.NewAuditRepository(testDB.Pool)
	auditSvc := service.NewAuditService(auditRepo, log)
	return service.NewInventoryService(invRepo, txm, auditSvc, log)
}

// --- Test 4: inventory adjust via service ---

func TestInventoryAdjust_HappyPath(t *testing.T) {
	ctx := context.Background()

	if err := testDB.TruncateAll(ctx); err != nil {
		t.Fatalf("truncate: %v", err)
	}

	seed, err := testutil.SeedAll(ctx, testDB.Pool, 40)
	if err != nil {
		t.Fatalf("seed: %v", err)
	}

	svc := newInventoryService()

	// Positive adjustment
	newQty, err := svc.Adjust(ctx, service.AdjustInventoryRequest{
		TenantID:  seed.TenantID,
		ActorID:   seed.OwnerID,
		BranchID:  seed.BranchID,
		ProductID: seed.ProductID,
		Delta:     10,
		Notes:     "restock",
	})
	if err != nil {
		t.Fatalf("Adjust (+10): %v", err)
	}
	if newQty != 50 {
		t.Errorf("after +10: got %d, want 50", newQty)
	}

	// Negative adjustment
	newQty, err = svc.Adjust(ctx, service.AdjustInventoryRequest{
		TenantID:  seed.TenantID,
		ActorID:   seed.OwnerID,
		BranchID:  seed.BranchID,
		ProductID: seed.ProductID,
		Delta:     -15,
		Notes:     "damaged goods",
	})
	if err != nil {
		t.Fatalf("Adjust (-15): %v", err)
	}
	if newQty != 35 {
		t.Errorf("after -15: got %d, want 35", newQty)
	}

	// Verify in DB
	qty, _ := testutil.GetInventoryQuantity(ctx, testDB.Pool, seed.BranchID, seed.ProductID)
	if qty != 35 {
		t.Errorf("DB quantity = %d, want 35", qty)
	}

	// Verify movements: initial seed doesn't create a movement, so we have 2 from adjustments
	movCount, _ := testutil.CountRows(ctx, testDB.Pool, "inventory_movements")
	if movCount != 2 {
		t.Errorf("inventory_movements = %d, want 2", movCount)
	}

	// Verify audit logs
	auditCount, _ := testutil.CountRows(ctx, testDB.Pool, "audit_logs")
	if auditCount != 2 {
		t.Errorf("audit_logs = %d, want 2", auditCount)
	}
}

// --- Test 5: concurrent inventory mutations ---

func TestInventoryAdjust_ConcurrentSafety(t *testing.T) {
	ctx := context.Background()

	if err := testDB.TruncateAll(ctx); err != nil {
		t.Fatalf("truncate: %v", err)
	}

	seed, err := testutil.SeedAll(ctx, testDB.Pool, 1000)
	if err != nil {
		t.Fatalf("seed: %v", err)
	}

	// 20 concurrent goroutines, each deducting 5 units.
	// Expected final quantity: 1000 - (20 * 5) = 900
	const numWorkers = 20
	const deductionPerWorker = 5

	var wg sync.WaitGroup
	errCh := make(chan error, numWorkers)

	for i := 0; i < numWorkers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()

			// Each goroutine gets its own service instance with its own pool reference
			// but they all point to the same DB, testing real concurrency.
			svc := newInventoryService()

			_, err := svc.Adjust(ctx, service.AdjustInventoryRequest{
				TenantID:  seed.TenantID,
				ActorID:   seed.OwnerID,
				BranchID:  seed.BranchID,
				ProductID: seed.ProductID,
				Delta:     -deductionPerWorker,
				Notes:     "concurrent test",
			})
			if err != nil {
				errCh <- err
			}
		}()
	}

	wg.Wait()
	close(errCh)

	for err := range errCh {
		t.Errorf("worker error: %v", err)
	}

	// Verify final quantity
	qty, err := testutil.GetInventoryQuantity(ctx, testDB.Pool, seed.BranchID, seed.ProductID)
	if err != nil {
		t.Fatalf("get inventory: %v", err)
	}

	expected := 1000 - (numWorkers * deductionPerWorker)
	if qty != expected {
		t.Errorf("final inventory = %d, want %d (lost updates detected)", qty, expected)
	}

	// Verify correct number of movement rows
	movCount, _ := testutil.CountRows(ctx, testDB.Pool, "inventory_movements")
	if movCount != numWorkers {
		t.Errorf("inventory_movements = %d, want %d", movCount, numWorkers)
	}
}

// Test concurrent additions and deductions simultaneously
func TestInventoryAdjust_MixedConcurrency(t *testing.T) {
	ctx := context.Background()

	if err := testDB.TruncateAll(ctx); err != nil {
		t.Fatalf("truncate: %v", err)
	}

	seed, err := testutil.SeedAll(ctx, testDB.Pool, 500)
	if err != nil {
		t.Fatalf("seed: %v", err)
	}

	// 10 goroutines add 10, 10 goroutines deduct 10 => net effect = 0
	const numEach = 10
	const delta = 10

	var wg sync.WaitGroup
	errCh := make(chan error, numEach*2)

	for i := 0; i < numEach; i++ {
		wg.Add(2)

		// Adder
		go func() {
			defer wg.Done()
			svc := newInventoryService()
			_, err := svc.Adjust(ctx, service.AdjustInventoryRequest{
				TenantID: seed.TenantID, ActorID: seed.OwnerID,
				BranchID: seed.BranchID, ProductID: seed.ProductID,
				Delta: delta, Notes: "add",
			})
			if err != nil {
				errCh <- err
			}
		}()

		// Deducter
		go func() {
			defer wg.Done()
			svc := newInventoryService()
			_, err := svc.Adjust(ctx, service.AdjustInventoryRequest{
				TenantID: seed.TenantID, ActorID: seed.OwnerID,
				BranchID: seed.BranchID, ProductID: seed.ProductID,
				Delta: -delta, Notes: "deduct",
			})
			if err != nil {
				errCh <- err
			}
		}()
	}

	wg.Wait()
	close(errCh)

	for err := range errCh {
		t.Errorf("worker error: %v", err)
	}

	qty, _ := testutil.GetInventoryQuantity(ctx, testDB.Pool, seed.BranchID, seed.ProductID)
	if qty != 500 {
		t.Errorf("final inventory = %d, want 500 (net zero change)", qty)
	}
}
