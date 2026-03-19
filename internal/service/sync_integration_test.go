//go:build integration

package service_test

import (
	"context"
	"encoding/json"
	"log/slog"
	"os"
	"testing"

	"github.com/google/uuid"
	"github.com/supermarket-shelfer/shelfer-api/internal/platform/db"
	"github.com/supermarket-shelfer/shelfer-api/internal/repository"
	"github.com/supermarket-shelfer/shelfer-api/internal/service"
	"github.com/supermarket-shelfer/shelfer-api/internal/testutil"
)

var (
	testDB  *testutil.TestDB
	testLog *slog.Logger
)

func TestMain(m *testing.M) {
	testLog = slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelWarn}))
	ctx := context.Background()

	var err error
	testDB, err = testutil.SetupTestDB(ctx)
	if err != nil {
		slog.Error("failed to setup test DB", "error", err)
		os.Exit(1)
	}

	code := m.Run()

	testDB.Teardown(ctx)
	os.Exit(code)
}

func newSyncService() *service.SyncService {
	log := slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelWarn}))
	txm := db.NewTxManager(testDB.Pool)
	syncRepo := repository.NewSyncEventRepository(testDB.Pool)
	deviceRepo := repository.NewDeviceRepository(testDB.Pool)
	return service.NewSyncService(syncRepo, deviceRepo, repository.NewActivityRepository(testDB.Pool), txm, nil, log)
}

// --- Test 1: sale.created happy path ---

func TestSyncSaleCreated_HappyPath(t *testing.T) {
	ctx := context.Background()

	if err := testDB.TruncateAll(ctx); err != nil {
		t.Fatalf("truncate: %v", err)
	}

	seed, err := testutil.SeedAll(ctx, testDB.Pool, 100)
	if err != nil {
		t.Fatalf("seed: %v", err)
	}

	svc := newSyncService()

	salePayload := service.SaleCreatedPayload{
		ExternalSaleRef: "SALE-001",
		CashierID:       seed.OwnerID,
		TotalAmount:     5000,
		PaymentMethod:   "cash",
		SoldAt:          "2025-01-15T10:30:00Z",
		Items: []service.SaleItemPayload{
			{ProductID: seed.ProductID, Quantity: 3, UnitPrice: 2500, LineTotal: 7500},
		},
	}
	payloadJSON, _ := json.Marshal(salePayload)

	eventID := "evt-sale-001"
	req := service.SyncBatchRequest{
		TenantID: seed.TenantID,
		BranchID: seed.BranchID,
		DeviceID: seed.DeviceID,
		Events: []service.SyncEventInput{
			{
				EventID:       eventID,
				EventType:     "sale.created",
				AggregateType: "sale",
				AggregateID:   "SALE-001",
				Payload:       payloadJSON,
			},
		},
	}

	resp, err := svc.ProcessBatch(ctx, req)
	if err != nil {
		t.Fatalf("ProcessBatch: %v", err)
	}

	if len(resp.Results) != 1 {
		t.Fatalf("expected 1 result, got %d", len(resp.Results))
	}
	if resp.Results[0].Status != "processed" {
		t.Fatalf("expected status 'processed', got %q (error: %s)", resp.Results[0].Status, resp.Results[0].Error)
	}

	// Verify sync_events row
	status, err := testutil.GetSyncEventStatus(ctx, testDB.Pool, seed.TenantID, seed.DeviceID, eventID)
	if err != nil {
		t.Fatalf("get sync event status: %v", err)
	}
	if status != "processed" {
		t.Errorf("sync event status = %q, want 'processed'", status)
	}

	// Verify sale row exists
	salesCount, err := testutil.CountRows(ctx, testDB.Pool, "sales")
	if err != nil {
		t.Fatalf("count sales: %v", err)
	}
	if salesCount != 1 {
		t.Errorf("sales count = %d, want 1", salesCount)
	}

	// Verify sale_items
	itemsCount, err := testutil.CountRows(ctx, testDB.Pool, "sale_items")
	if err != nil {
		t.Fatalf("count sale_items: %v", err)
	}
	if itemsCount != 1 {
		t.Errorf("sale_items count = %d, want 1", itemsCount)
	}

	// Verify inventory decreased: 100 - 3 = 97
	qty, err := testutil.GetInventoryQuantity(ctx, testDB.Pool, seed.BranchID, seed.ProductID)
	if err != nil {
		t.Fatalf("get inventory: %v", err)
	}
	if qty != 97 {
		t.Errorf("inventory quantity = %d, want 97", qty)
	}

	// Verify inventory_movements row
	movCount, err := testutil.CountRows(ctx, testDB.Pool, "inventory_movements")
	if err != nil {
		t.Fatalf("count movements: %v", err)
	}
	if movCount != 1 {
		t.Errorf("inventory_movements count = %d, want 1", movCount)
	}
}

// --- Test 2: sale.created rollback on failure ---

func TestSyncSaleCreated_RollbackOnInvalidProduct(t *testing.T) {
	ctx := context.Background()

	if err := testDB.TruncateAll(ctx); err != nil {
		t.Fatalf("truncate: %v", err)
	}

	seed, err := testutil.SeedAll(ctx, testDB.Pool, 50)
	if err != nil {
		t.Fatalf("seed: %v", err)
	}

	svc := newSyncService()

	// Use a non-existent product ID - the INSERT into sale_items will reference
	// a product_id that doesn't exist, violating the FK constraint.
	badProductID := uuid.New()

	salePayload := service.SaleCreatedPayload{
		ExternalSaleRef: "SALE-BAD",
		CashierID:       seed.OwnerID,
		TotalAmount:     1000,
		PaymentMethod:   "cash",
		SoldAt:          "2025-01-15T11:00:00Z",
		Items: []service.SaleItemPayload{
			{ProductID: badProductID, Quantity: 2, UnitPrice: 500, LineTotal: 1000},
		},
	}
	payloadJSON, _ := json.Marshal(salePayload)

	resp, err := svc.ProcessBatch(ctx, service.SyncBatchRequest{
		TenantID: seed.TenantID,
		BranchID: seed.BranchID,
		DeviceID: seed.DeviceID,
		Events: []service.SyncEventInput{
			{
				EventID:       "evt-bad-sale",
				EventType:     "sale.created",
				AggregateType: "sale",
				AggregateID:   "SALE-BAD",
				Payload:       payloadJSON,
			},
		},
	})
	if err != nil {
		t.Fatalf("ProcessBatch: %v", err)
	}

	if resp.Results[0].Status != "failed" {
		t.Errorf("expected status 'failed', got %q", resp.Results[0].Status)
	}

	// Verify no sale row exists (rolled back)
	salesCount, _ := testutil.CountRows(ctx, testDB.Pool, "sales")
	if salesCount != 0 {
		t.Errorf("sales count = %d after rollback, want 0", salesCount)
	}

	// Verify no sale_items
	itemsCount, _ := testutil.CountRows(ctx, testDB.Pool, "sale_items")
	if itemsCount != 0 {
		t.Errorf("sale_items count = %d after rollback, want 0", itemsCount)
	}

	// Verify inventory unchanged
	qty, err := testutil.GetInventoryQuantity(ctx, testDB.Pool, seed.BranchID, seed.ProductID)
	if err != nil {
		t.Fatalf("get inventory: %v", err)
	}
	if qty != 50 {
		t.Errorf("inventory quantity = %d after rollback, want 50", qty)
	}

	// Verify no inventory_movements
	movCount, _ := testutil.CountRows(ctx, testDB.Pool, "inventory_movements")
	if movCount != 0 {
		t.Errorf("inventory_movements count = %d after rollback, want 0", movCount)
	}
}

// --- Test 3: sync idempotency ---

func TestSyncIdempotency_DuplicateEventSkipped(t *testing.T) {
	ctx := context.Background()

	if err := testDB.TruncateAll(ctx); err != nil {
		t.Fatalf("truncate: %v", err)
	}

	seed, err := testutil.SeedAll(ctx, testDB.Pool, 100)
	if err != nil {
		t.Fatalf("seed: %v", err)
	}

	svc := newSyncService()

	salePayload := service.SaleCreatedPayload{
		ExternalSaleRef: "SALE-IDEM",
		CashierID:       seed.OwnerID,
		TotalAmount:     2500,
		PaymentMethod:   "cash",
		SoldAt:          "2025-01-15T12:00:00Z",
		Items: []service.SaleItemPayload{
			{ProductID: seed.ProductID, Quantity: 5, UnitPrice: 2500, LineTotal: 12500},
		},
	}
	payloadJSON, _ := json.Marshal(salePayload)

	eventID := "evt-idempotent-001"
	event := service.SyncEventInput{
		EventID:       eventID,
		EventType:     "sale.created",
		AggregateType: "sale",
		AggregateID:   "SALE-IDEM",
		Payload:       payloadJSON,
	}

	batchReq := service.SyncBatchRequest{
		TenantID: seed.TenantID,
		BranchID: seed.BranchID,
		DeviceID: seed.DeviceID,
		Events:   []service.SyncEventInput{event},
	}

	// First submission
	resp1, _ := svc.ProcessBatch(ctx, batchReq)
	if resp1.Results[0].Status != "processed" {
		t.Fatalf("first submission: expected 'processed', got %q (%s)", resp1.Results[0].Status, resp1.Results[0].Error)
	}

	// Second submission with same event_id
	resp2, _ := svc.ProcessBatch(ctx, batchReq)
	if resp2.Results[0].Status != "skipped" {
		t.Errorf("second submission: expected 'skipped', got %q", resp2.Results[0].Status)
	}

	// Verify only ONE sale exists
	salesCount, _ := testutil.CountRows(ctx, testDB.Pool, "sales")
	if salesCount != 1 {
		t.Errorf("sales count = %d, want 1 (idempotency violation)", salesCount)
	}

	// Verify inventory deducted only once: 100 - 5 = 95
	qty, _ := testutil.GetInventoryQuantity(ctx, testDB.Pool, seed.BranchID, seed.ProductID)
	if qty != 95 {
		t.Errorf("inventory = %d, want 95 (deducted twice?)", qty)
	}

	// Verify only 1 movement row
	movCount, _ := testutil.CountRows(ctx, testDB.Pool, "inventory_movements")
	if movCount != 1 {
		t.Errorf("inventory_movements = %d, want 1", movCount)
	}
}

func TestSyncIdempotency_FailedEventRetry(t *testing.T) {
	ctx := context.Background()

	if err := testDB.TruncateAll(ctx); err != nil {
		t.Fatalf("truncate: %v", err)
	}

	seed, err := testutil.SeedAll(ctx, testDB.Pool, 50)
	if err != nil {
		t.Fatalf("seed: %v", err)
	}

	svc := newSyncService()

	eventID := "evt-retry-001"

	// First: submit with bad payload to cause failure
	badPayload, _ := json.Marshal(map[string]string{"invalid": "data"})
	failReq := service.SyncBatchRequest{
		TenantID: seed.TenantID,
		BranchID: seed.BranchID,
		DeviceID: seed.DeviceID,
		Events: []service.SyncEventInput{
			{
				EventID:       eventID,
				EventType:     "sale.created",
				AggregateType: "sale",
				AggregateID:   "SALE-RETRY",
				Payload:       badPayload,
			},
		},
	}

	resp1, _ := svc.ProcessBatch(ctx, failReq)
	if resp1.Results[0].Status != "failed" {
		t.Fatalf("first submission: expected 'failed', got %q", resp1.Results[0].Status)
	}

	// Retry with correct payload
	goodPayload, _ := json.Marshal(service.SaleCreatedPayload{
		ExternalSaleRef: "SALE-RETRY",
		CashierID:       seed.OwnerID,
		TotalAmount:     2500,
		PaymentMethod:   "cash",
		SoldAt:          "2025-01-15T13:00:00Z",
		Items: []service.SaleItemPayload{
			{ProductID: seed.ProductID, Quantity: 2, UnitPrice: 2500, LineTotal: 5000},
		},
	})

	retryReq := service.SyncBatchRequest{
		TenantID: seed.TenantID,
		BranchID: seed.BranchID,
		DeviceID: seed.DeviceID,
		Events: []service.SyncEventInput{
			{
				EventID:       eventID,
				EventType:     "sale.created",
				AggregateType: "sale",
				AggregateID:   "SALE-RETRY",
				Payload:       goodPayload,
			},
		},
	}

	resp2, _ := svc.ProcessBatch(ctx, retryReq)
	if resp2.Results[0].Status != "processed" {
		t.Fatalf("retry submission: expected 'processed', got %q (%s)", resp2.Results[0].Status, resp2.Results[0].Error)
	}

	// Verify sale exists
	salesCount, _ := testutil.CountRows(ctx, testDB.Pool, "sales")
	if salesCount != 1 {
		t.Errorf("sales count = %d, want 1", salesCount)
	}

	// Verify inventory: 50 - 2 = 48
	qty, _ := testutil.GetInventoryQuantity(ctx, testDB.Pool, seed.BranchID, seed.ProductID)
	if qty != 48 {
		t.Errorf("inventory = %d, want 48", qty)
	}

	// Verify sync event is marked processed
	status, _ := testutil.GetSyncEventStatus(ctx, testDB.Pool, seed.TenantID, seed.DeviceID, eventID)
	if status != "processed" {
		t.Errorf("sync event status = %q, want 'processed'", status)
	}
}

// --- Test: inventory.adjusted via sync ---

func TestSyncInventoryAdjusted(t *testing.T) {
	ctx := context.Background()

	if err := testDB.TruncateAll(ctx); err != nil {
		t.Fatalf("truncate: %v", err)
	}

	seed, err := testutil.SeedAll(ctx, testDB.Pool, 30)
	if err != nil {
		t.Fatalf("seed: %v", err)
	}

	svc := newSyncService()

	adjPayload := service.InventoryAdjustedPayload{
		ProductID: seed.ProductID,
		Delta:     20,
		Notes:     "restock from supplier",
	}
	payloadJSON, _ := json.Marshal(adjPayload)

	resp, _ := svc.ProcessBatch(ctx, service.SyncBatchRequest{
		TenantID: seed.TenantID,
		BranchID: seed.BranchID,
		DeviceID: seed.DeviceID,
		Events: []service.SyncEventInput{
			{
				EventID:       "evt-adj-001",
				EventType:     "inventory.adjusted",
				AggregateType: "inventory",
				AggregateID:   seed.ProductID.String(),
				Payload:       payloadJSON,
			},
		},
	})

	if resp.Results[0].Status != "processed" {
		t.Fatalf("expected 'processed', got %q (%s)", resp.Results[0].Status, resp.Results[0].Error)
	}

	// Verify inventory: 30 + 20 = 50
	qty, _ := testutil.GetInventoryQuantity(ctx, testDB.Pool, seed.BranchID, seed.ProductID)
	if qty != 50 {
		t.Errorf("inventory = %d, want 50", qty)
	}

	// Verify movement row
	movCount, _ := testutil.CountRows(ctx, testDB.Pool, "inventory_movements")
	if movCount != 1 {
		t.Errorf("inventory_movements = %d, want 1", movCount)
	}
}

// --- Test: multiple events in one batch ---

func TestSyncBatch_MultipleEvents(t *testing.T) {
	ctx := context.Background()

	if err := testDB.TruncateAll(ctx); err != nil {
		t.Fatalf("truncate: %v", err)
	}

	seed, err := testutil.SeedAll(ctx, testDB.Pool, 100)
	if err != nil {
		t.Fatalf("seed: %v", err)
	}

	svc := newSyncService()

	// Event 1: sale
	sale1, _ := json.Marshal(service.SaleCreatedPayload{
		ExternalSaleRef: "BATCH-SALE-1",
		CashierID:       seed.OwnerID,
		TotalAmount:     2500,
		PaymentMethod:   "cash",
		SoldAt:          "2025-01-15T14:00:00Z",
		Items: []service.SaleItemPayload{
			{ProductID: seed.ProductID, Quantity: 10, UnitPrice: 2500, LineTotal: 25000},
		},
	})

	// Event 2: inventory adjustment
	adj, _ := json.Marshal(service.InventoryAdjustedPayload{
		ProductID: seed.ProductID,
		Delta:     5,
		Notes:     "found extra stock",
	})

	resp, _ := svc.ProcessBatch(ctx, service.SyncBatchRequest{
		TenantID: seed.TenantID,
		BranchID: seed.BranchID,
		DeviceID: seed.DeviceID,
		Events: []service.SyncEventInput{
			{EventID: "batch-evt-1", EventType: "sale.created", AggregateType: "sale", AggregateID: "S1", Payload: sale1},
			{EventID: "batch-evt-2", EventType: "inventory.adjusted", AggregateType: "inventory", AggregateID: seed.ProductID.String(), Payload: adj},
		},
	})

	if len(resp.Results) != 2 {
		t.Fatalf("expected 2 results, got %d", len(resp.Results))
	}
	for i, r := range resp.Results {
		if r.Status != "processed" {
			t.Errorf("event %d: expected 'processed', got %q (%s)", i, r.Status, r.Error)
		}
	}

	// Inventory: 100 - 10 (sale) + 5 (adjustment) = 95
	qty, _ := testutil.GetInventoryQuantity(ctx, testDB.Pool, seed.BranchID, seed.ProductID)
	if qty != 95 {
		t.Errorf("inventory = %d, want 95", qty)
	}
}
