package service

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/supermarket-shelfer/shelfer-api/internal/domain"
	"github.com/supermarket-shelfer/shelfer-api/internal/platform/db"
	"github.com/supermarket-shelfer/shelfer-api/internal/platform/id"
	"github.com/supermarket-shelfer/shelfer-api/internal/platform/importer"
	"github.com/supermarket-shelfer/shelfer-api/internal/platform/timeutil"
	"github.com/supermarket-shelfer/shelfer-api/internal/repository"
	"github.com/supermarket-shelfer/shelfer-api/internal/types"
)

var (
	ErrImportAlreadyCommitted = fmt.Errorf("%w: import already committed", types.ErrConflict)
	ErrImportCommitNotAllowed = fmt.Errorf("%w: import has no valid rows", types.ErrInvalidInput)
	ErrImportParseFailed      = fmt.Errorf("%w: failed to parse import file", types.ErrInvalidInput)
)

type ImportService struct {
	imports    *repository.ImportJobRepository
	products   *repository.ProductRepository
	inventory  *repository.InventoryRepository
	branches   *repository.BranchRepository
	audit      *AuditService
	txm        *db.TxManager
	log        *slog.Logger
}

func NewImportService(
	imports *repository.ImportJobRepository,
	products *repository.ProductRepository,
	inventory *repository.InventoryRepository,
	branches *repository.BranchRepository,
	audit *AuditService,
	txm *db.TxManager,
	log *slog.Logger,
) *ImportService {
	return &ImportService{
		imports: imports, products: products, inventory: inventory,
		branches: branches, audit: audit, txm: txm, log: log,
	}
}

// --- Upload + Parse ---

type UploadInput struct {
	TenantID  uuid.UUID
	ActorID   uuid.UUID
	Filename  string
	FileType  string // "csv"
	Mapping   domain.ColumnMapping
	FileBody  io.Reader
}

func (s *ImportService) UploadAndParse(ctx context.Context, input UploadInput) (*domain.ImportJob, error) {
	if input.FileType != "csv" {
		return nil, fmt.Errorf("%w: only csv is supported", types.ErrInvalidInput)
	}

	headers, rawRows, err := importer.ParseCSV(input.FileBody)
	if err != nil {
		return nil, ErrImportParseFailed
	}

	mapping := input.Mapping
	if len(mapping) == 0 {
		mapping = importer.AutoMapping(headers)
	}

	// Resolve branches for validation
	branchMap, err := s.buildBranchCodeMap(ctx, input.TenantID)
	if err != nil {
		return nil, fmt.Errorf("load branches: %w", err)
	}

	singleBranchID := uuid.Nil
	if len(branchMap) == 1 {
		for _, bid := range branchMap {
			singleBranchID = bid
		}
	}

	now := timeutil.Now()
	mappingJSON, _ := json.Marshal(mapping)
	job := &domain.ImportJob{
		ID: id.New(), TenantID: input.TenantID, UploadedByUserID: input.ActorID,
		ImportType: "product_catalog", SourceFilename: input.Filename, FileType: input.FileType,
		Status: domain.ImportPreviewReady, MappingJSON: mappingJSON, ErrorSummary: json.RawMessage("{}"),
		CreatedAt: now, UpdatedAt: now,
	}

	validCount, invalidCount := 0, 0
	var jobRows []*domain.ImportJobRow

	for i, raw := range rawRows {
		np := importer.ApplyMapping(raw, mapping)
		errs := importer.ValidateProduct(np)

		// Branch validation
		if np.BranchCode != "" {
			if _, ok := branchMap[np.BranchCode]; !ok {
				errs = append(errs, fmt.Sprintf("branch_code '%s' not found", np.BranchCode))
			}
		} else if np.OpeningStock > 0 && singleBranchID == uuid.Nil && len(branchMap) > 1 {
			errs = append(errs, "branch_code required when tenant has multiple branches and opening_stock > 0")
		}

		rawJSON, _ := json.Marshal(raw)
		normJSON, _ := json.Marshal(np)
		errJSON, _ := json.Marshal(errs)

		status := domain.RowValid
		if len(errs) > 0 {
			status = domain.RowInvalid
			invalidCount++
		} else {
			validCount++
		}

		jobRows = append(jobRows, &domain.ImportJobRow{
			ID: id.New(), ImportJobID: job.ID, RowNumber: i + 1,
			RawDataJSON: rawJSON, NormalizedDataJSON: normJSON,
			Status: status, ErrorMessages: errJSON, CreatedAt: now, UpdatedAt: now,
		})
	}

	job.TotalRows = len(rawRows)
	job.ValidRows = validCount
	job.InvalidRows = invalidCount

	if err := s.imports.Create(ctx, job); err != nil {
		return nil, fmt.Errorf("create import job: %w", err)
	}

	for _, row := range jobRows {
		if err := s.imports.CreateRow(ctx, row); err != nil {
			return nil, fmt.Errorf("create import row: %w", err)
		}
	}

	s.audit.Record(ctx, input.TenantID, input.ActorID, "import.uploaded", "import_job", job.ID.String(),
		map[string]any{"filename": input.Filename, "total_rows": job.TotalRows, "valid_rows": validCount})

	s.log.Info("import parsed", "job_id", job.ID, "total", job.TotalRows, "valid", validCount, "invalid", invalidCount)
	return job, nil
}

// --- Commit ---

func (s *ImportService) Commit(ctx context.Context, tenantID, jobID, actorID uuid.UUID) (*domain.ImportJob, error) {
	job, err := s.imports.GetByIDForTenant(ctx, tenantID, jobID)
	if err != nil {
		return nil, err
	}

	if job.Status == domain.ImportCommitted {
		return nil, ErrImportAlreadyCommitted
	}
	if job.ValidRows == 0 {
		return nil, ErrImportCommitNotAllowed
	}

	validRows, err := s.imports.GetValidRows(ctx, jobID)
	if err != nil {
		return nil, fmt.Errorf("get valid rows: %w", err)
	}

	branchMap, err := s.buildBranchCodeMap(ctx, tenantID)
	if err != nil {
		return nil, fmt.Errorf("load branches: %w", err)
	}

	singleBranchID := uuid.Nil
	if len(branchMap) == 1 {
		for _, bid := range branchMap {
			singleBranchID = bid
		}
	}

	committedCount := 0
	now := timeutil.Now()

	for _, row := range validRows {
		var np domain.NormalizedProduct
		if err := json.Unmarshal(row.NormalizedDataJSON, &np); err != nil {
			continue
		}

		rowErr := s.txm.RunInTx(ctx, func(tx pgx.Tx) error {
			txProducts := repository.NewProductRepository(tx)
			txInventory := repository.NewInventoryRepository(tx)

			// Generate SKU if missing
			sku := np.SKU
			if sku == "" {
				sku = fmt.Sprintf("IMP-%s", id.NewString()[:8])
			}

			product := &domain.Product{
				ID: id.New(), TenantID: tenantID, SKU: sku, Barcode: np.Barcode,
				Name: np.Name, Category: np.Category, BasePrice: np.BasePrice, CostPrice: np.CostPrice,
				ReorderLevel: np.ReorderLevel, IsActive: true, CreatedAt: now, UpdatedAt: now,
			}

			// Upsert by SKU
			_, upsertErr := tx.Exec(ctx,
				`INSERT INTO products (id, tenant_id, sku, barcode, name, category, base_price, cost_price, reorder_level, is_active, created_at, updated_at)
				 VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12)
				 ON CONFLICT (tenant_id, sku) DO UPDATE SET
					barcode = EXCLUDED.barcode, name = EXCLUDED.name, category = EXCLUDED.category,
					base_price = EXCLUDED.base_price, cost_price = EXCLUDED.cost_price,
					reorder_level = EXCLUDED.reorder_level, updated_at = EXCLUDED.updated_at`,
				product.ID, tenantID, sku, np.Barcode, np.Name, np.Category,
				np.BasePrice, np.CostPrice, np.ReorderLevel, true, now, now,
			)
			if upsertErr != nil {
				return fmt.Errorf("upsert product: %w", upsertErr)
			}

			// Resolve actual product ID (may be existing if upserted)
			var productID uuid.UUID
			tx.QueryRow(ctx, `SELECT id FROM products WHERE tenant_id = $1 AND sku = $2`, tenantID, sku).Scan(&productID)
			_ = txProducts

			// Opening stock
			if np.OpeningStock > 0 {
				branchID := singleBranchID
				if np.BranchCode != "" {
					branchID = branchMap[np.BranchCode]
				}
				if branchID != uuid.Nil {
					_, err := txInventory.UpsertQuantityLocked(ctx, tenantID, branchID, productID, np.OpeningStock)
					if err != nil {
						return fmt.Errorf("set opening stock: %w", err)
					}
					// Movement
					mvmt := &domain.InventoryMovement{
						ID: id.New(), TenantID: tenantID, BranchID: branchID, ProductID: productID,
						MovementType: domain.MovementRestock, QuantityDelta: np.OpeningStock,
						ReferenceType: "import", ReferenceID: jobID.String(), CreatedAt: now,
					}
					if err := txInventory.CreateMovement(ctx, mvmt); err != nil {
						return fmt.Errorf("create movement: %w", err)
					}
				}
			}

			return nil
		})

		if rowErr == nil {
			s.imports.UpdateRowStatus(ctx, row.ID, domain.RowImported)
			committedCount++
		} else {
			s.log.Error("import row commit failed", "row", row.RowNumber, "error", rowErr)
		}
	}

	job.CommittedRows = committedCount
	job.Status = domain.ImportCommitted
	job.CommittedAt = &now
	job.UpdatedAt = now
	s.imports.Update(ctx, job)

	s.audit.Record(ctx, tenantID, actorID, "import.committed", "import_job", job.ID.String(),
		map[string]any{"committed_rows": committedCount})

	s.log.Info("import committed", "job_id", jobID, "committed", committedCount)
	return job, nil
}

// --- Read ---

func (s *ImportService) GetJob(ctx context.Context, tenantID, jobID uuid.UUID) (*domain.ImportJob, error) {
	return s.imports.GetByIDForTenant(ctx, tenantID, jobID)
}

func (s *ImportService) ListJobs(ctx context.Context, tenantID uuid.UUID, params types.PaginationParams) ([]domain.ImportJob, int, error) {
	return s.imports.ListByTenant(ctx, tenantID, params)
}

func (s *ImportService) GetRows(ctx context.Context, tenantID, jobID uuid.UUID, statusFilter string, params types.PaginationParams) ([]domain.ImportJobRow, int, error) {
	// Verify tenant owns this job
	if _, err := s.imports.GetByIDForTenant(ctx, tenantID, jobID); err != nil {
		return nil, 0, err
	}
	return s.imports.GetRows(ctx, jobID, statusFilter, params)
}

// Admin
func (s *ImportService) AdminGetJob(ctx context.Context, jobID uuid.UUID) (*domain.ImportJob, error) {
	return s.imports.GetByID(ctx, jobID)
}

func (s *ImportService) AdminListJobs(ctx context.Context, params types.PaginationParams) ([]domain.ImportJob, int, error) {
	return s.imports.ListAll(ctx, params)
}

// --- helpers ---

func (s *ImportService) buildBranchCodeMap(ctx context.Context, tenantID uuid.UUID) (map[string]uuid.UUID, error) {
	branches, _, err := s.branches.ListByTenant(ctx, tenantID, true, types.PaginationParams{Page: 1, PerPage: 100})
	if err != nil {
		return nil, err
	}
	m := make(map[string]uuid.UUID, len(branches))
	for _, b := range branches {
		m[b.Code] = b.ID
	}
	return m, nil
}
