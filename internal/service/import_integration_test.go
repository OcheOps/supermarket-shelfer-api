//go:build integration

package service_test

import (
	"context"
	"strings"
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

func newImportService() *service.ImportService {
	txm := db.NewTxManager(testDB.Pool)
	importRepo := repository.NewImportJobRepository(testDB.Pool)
	productRepo := repository.NewProductRepository(testDB.Pool)
	invRepo := repository.NewInventoryRepository(testDB.Pool)
	branchRepo := repository.NewBranchRepository(testDB.Pool)
	auditRepo := repository.NewAuditRepository(testDB.Pool)
	auditSvc := service.NewAuditService(auditRepo, testLog)
	return service.NewImportService(importRepo, productRepo, invRepo, branchRepo, auditSvc, txm, testLog)
}

func csvReader(data string) *strings.Reader {
	return strings.NewReader(data)
}

// Test 1: CSV import happy path
func TestImport_CSV_HappyPath(t *testing.T) {
	ctx := context.Background()
	if err := testDB.TruncateAll(ctx); err != nil {
		t.Fatalf("truncate: %v", err)
	}

	seed, err := testutil.SeedAll(ctx, testDB.Pool, 0)
	if err != nil {
		t.Fatalf("seed: %v", err)
	}

	svc := newImportService()

	csv := "name,sku,base_price,cost_price,opening_stock\nRice 5kg,RICE-IMP,2500,2000,100\nFlour 2kg,FLOUR-IMP,1200,900,50\n"

	job, err := svc.UploadAndParse(ctx, service.UploadInput{
		TenantID: seed.TenantID, ActorID: seed.OwnerID,
		Filename: "products.csv", FileType: "csv",
		FileBody: csvReader(csv),
	})
	if err != nil {
		t.Fatalf("UploadAndParse: %v", err)
	}

	if job.Status != domain.ImportPreviewReady {
		t.Errorf("status = %q, want preview_ready", job.Status)
	}
	if job.TotalRows != 2 {
		t.Errorf("total_rows = %d, want 2", job.TotalRows)
	}
	if job.ValidRows != 2 {
		t.Errorf("valid_rows = %d, want 2", job.ValidRows)
	}

	// Commit
	committed, err := svc.Commit(ctx, seed.TenantID, job.ID, seed.OwnerID)
	if err != nil {
		t.Fatalf("Commit: %v", err)
	}
	if committed.CommittedRows != 2 {
		t.Errorf("committed_rows = %d, want 2", committed.CommittedRows)
	}
	if committed.Status != domain.ImportCommitted {
		t.Errorf("status = %q, want committed", committed.Status)
	}

	// Verify products created (seed already has 1 product)
	prodCount, _ := testutil.CountRows(ctx, testDB.Pool, "products")
	if prodCount != 3 { // 1 seeded + 2 imported
		t.Errorf("products = %d, want 3", prodCount)
	}

	// Verify inventory created
	qty, _ := testutil.GetInventoryQuantity(ctx, testDB.Pool, seed.BranchID, uuid.Nil)
	_ = qty // can't easily look up by SKU, check count instead
	invCount, _ := testutil.CountRows(ctx, testDB.Pool, "branch_inventory")
	if invCount < 2 { // at least 2 from import
		t.Errorf("branch_inventory = %d, want >= 2", invCount)
	}
}

// Test 2: Invalid row handling
func TestImport_InvalidRows(t *testing.T) {
	ctx := context.Background()
	if err := testDB.TruncateAll(ctx); err != nil {
		t.Fatalf("truncate: %v", err)
	}

	seed, err := testutil.SeedAll(ctx, testDB.Pool, 0)
	if err != nil {
		t.Fatalf("seed: %v", err)
	}

	svc := newImportService()

	// Row 1: valid. Row 2: missing name. Row 3: negative price.
	csv := "name,sku,base_price\nGood Product,GP-001,500\n,BAD-001,100\nNeg Price,NP-001,-50\n"

	job, err := svc.UploadAndParse(ctx, service.UploadInput{
		TenantID: seed.TenantID, ActorID: seed.OwnerID,
		Filename: "mixed.csv", FileType: "csv",
		FileBody: csvReader(csv),
	})
	if err != nil {
		t.Fatalf("UploadAndParse: %v", err)
	}

	if job.ValidRows != 1 {
		t.Errorf("valid_rows = %d, want 1", job.ValidRows)
	}
	if job.InvalidRows != 2 {
		t.Errorf("invalid_rows = %d, want 2", job.InvalidRows)
	}

	// Check row preview
	importRepo := repository.NewImportJobRepository(testDB.Pool)
	rows, _, _ := importRepo.GetRows(ctx, job.ID, "invalid", types.PaginationParams{Page: 1, PerPage: 10})
	if len(rows) != 2 {
		t.Errorf("invalid rows returned = %d, want 2", len(rows))
	}
}

// Test 3: Single-branch fallback
func TestImport_SingleBranchFallback(t *testing.T) {
	ctx := context.Background()
	if err := testDB.TruncateAll(ctx); err != nil {
		t.Fatalf("truncate: %v", err)
	}

	seed, err := testutil.SeedAll(ctx, testDB.Pool, 0)
	if err != nil {
		t.Fatalf("seed: %v", err)
	}

	svc := newImportService()

	// No branch_code column, tenant has 1 branch -> opening stock should go to that branch
	csv := "name,sku,opening_stock\nTest Product,TP-001,75\n"

	job, _ := svc.UploadAndParse(ctx, service.UploadInput{
		TenantID: seed.TenantID, ActorID: seed.OwnerID,
		Filename: "single.csv", FileType: "csv",
		FileBody: csvReader(csv),
	})

	if job.ValidRows != 1 {
		t.Fatalf("valid_rows = %d, want 1", job.ValidRows)
	}

	svc.Commit(ctx, seed.TenantID, job.ID, seed.OwnerID)

	// Verify stock went to the only branch
	var qty int
	testDB.Pool.QueryRow(ctx,
		`SELECT bi.quantity_on_hand FROM branch_inventory bi
		 JOIN products p ON p.id = bi.product_id
		 WHERE bi.branch_id = $1 AND p.sku = 'TP-001'`, seed.BranchID,
	).Scan(&qty)

	if qty != 75 {
		t.Errorf("opening stock = %d, want 75", qty)
	}
}

// Test 4: Multi-branch without branch_code -> invalid when stock > 0
func TestImport_MultiBranch_MissingBranch(t *testing.T) {
	ctx := context.Background()
	if err := testDB.TruncateAll(ctx); err != nil {
		t.Fatalf("truncate: %v", err)
	}

	seed, err := testutil.SeedAll(ctx, testDB.Pool, 0)
	if err != nil {
		t.Fatalf("seed: %v", err)
	}

	// Add a second branch
	now := timeutil.Now()
	repository.NewBranchRepository(testDB.Pool).Create(ctx, &domain.Branch{
		ID: id.New(), TenantID: seed.TenantID, Name: "Second Branch", Code: "B002",
		Address: "456 Ave", IsActive: true, CreatedAt: now, UpdatedAt: now,
	})

	svc := newImportService()

	// Row has opening_stock but no branch_code -> should be invalid
	csv := "name,sku,opening_stock\nTest Product,TP-MULTI,50\n"

	job, _ := svc.UploadAndParse(ctx, service.UploadInput{
		TenantID: seed.TenantID, ActorID: seed.OwnerID,
		Filename: "multi.csv", FileType: "csv",
		FileBody: csvReader(csv),
	})

	if job.InvalidRows != 1 {
		t.Errorf("invalid_rows = %d, want 1 (missing branch_code)", job.InvalidRows)
	}
}

// Test 5: Commit idempotency - double commit fails
func TestImport_DoubleCommit(t *testing.T) {
	ctx := context.Background()
	if err := testDB.TruncateAll(ctx); err != nil {
		t.Fatalf("truncate: %v", err)
	}

	seed, err := testutil.SeedAll(ctx, testDB.Pool, 0)
	if err != nil {
		t.Fatalf("seed: %v", err)
	}

	svc := newImportService()

	csv := "name,sku\nProduct A,PA-001\n"
	job, _ := svc.UploadAndParse(ctx, service.UploadInput{
		TenantID: seed.TenantID, ActorID: seed.OwnerID,
		Filename: "once.csv", FileType: "csv",
		FileBody: csvReader(csv),
	})

	// First commit succeeds
	_, err = svc.Commit(ctx, seed.TenantID, job.ID, seed.OwnerID)
	if err != nil {
		t.Fatalf("first Commit: %v", err)
	}

	// Second commit fails
	_, err = svc.Commit(ctx, seed.TenantID, job.ID, seed.OwnerID)
	if err == nil {
		t.Fatal("second Commit should fail")
	}
}

// Test 6: Tenant scoping
func TestImport_TenantScoping(t *testing.T) {
	ctx := context.Background()
	if err := testDB.TruncateAll(ctx); err != nil {
		t.Fatalf("truncate: %v", err)
	}

	seed, err := testutil.SeedAll(ctx, testDB.Pool, 0)
	if err != nil {
		t.Fatalf("seed: %v", err)
	}

	svc := newImportService()

	csv := "name,sku\nScoped Product,SP-001\n"
	job, _ := svc.UploadAndParse(ctx, service.UploadInput{
		TenantID: seed.TenantID, ActorID: seed.OwnerID,
		Filename: "scoped.csv", FileType: "csv",
		FileBody: csvReader(csv),
	})

	// Can access with correct tenant
	found, err := svc.GetJob(ctx, seed.TenantID, job.ID)
	if err != nil || found.ID != job.ID {
		t.Fatalf("GetJob own tenant: %v", err)
	}

	// Cannot access with wrong tenant
	_, err = svc.GetJob(ctx, uuid.New(), job.ID)
	if err == nil {
		t.Error("GetJob wrong tenant should fail")
	}
}
