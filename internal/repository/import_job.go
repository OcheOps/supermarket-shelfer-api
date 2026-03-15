package repository

import (
	"context"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/supermarket-shelfer/shelfer-api/internal/domain"
	"github.com/supermarket-shelfer/shelfer-api/internal/platform/db"
	"github.com/supermarket-shelfer/shelfer-api/internal/types"
)

type ImportJobRepository struct {
	db db.DBTX
}

func NewImportJobRepository(d db.DBTX) *ImportJobRepository {
	return &ImportJobRepository{db: d}
}

func (r *ImportJobRepository) Create(ctx context.Context, job *domain.ImportJob) error {
	query := `INSERT INTO import_jobs
		(id, tenant_id, uploaded_by_user_id, import_type, source_filename, file_type, status,
		 total_rows, valid_rows, invalid_rows, committed_rows, mapping_json, error_summary, created_at, updated_at)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15)`

	_, err := r.db.Exec(ctx, query,
		job.ID, job.TenantID, job.UploadedByUserID, job.ImportType, job.SourceFilename,
		job.FileType, job.Status, job.TotalRows, job.ValidRows, job.InvalidRows, job.CommittedRows,
		job.MappingJSON, job.ErrorSummary, job.CreatedAt, job.UpdatedAt,
	)
	if err != nil {
		return fmt.Errorf("insert import job: %w", err)
	}
	return nil
}

func (r *ImportJobRepository) Update(ctx context.Context, job *domain.ImportJob) error {
	query := `UPDATE import_jobs SET status=$1, total_rows=$2, valid_rows=$3, invalid_rows=$4,
		committed_rows=$5, mapping_json=$6, error_summary=$7, updated_at=$8, committed_at=$9
		WHERE id=$10`

	_, err := r.db.Exec(ctx, query,
		job.Status, job.TotalRows, job.ValidRows, job.InvalidRows, job.CommittedRows,
		job.MappingJSON, job.ErrorSummary, job.UpdatedAt, job.CommittedAt, job.ID,
	)
	if err != nil {
		return fmt.Errorf("update import job: %w", err)
	}
	return nil
}

func (r *ImportJobRepository) GetByID(ctx context.Context, id uuid.UUID) (*domain.ImportJob, error) {
	return r.scanJob(r.db.QueryRow(ctx,
		`SELECT id, tenant_id, uploaded_by_user_id, import_type, source_filename, file_type, status,
		 total_rows, valid_rows, invalid_rows, committed_rows, mapping_json, error_summary,
		 created_at, updated_at, committed_at
		 FROM import_jobs WHERE id = $1`, id,
	))
}

func (r *ImportJobRepository) GetByIDForTenant(ctx context.Context, tenantID, jobID uuid.UUID) (*domain.ImportJob, error) {
	return r.scanJob(r.db.QueryRow(ctx,
		`SELECT id, tenant_id, uploaded_by_user_id, import_type, source_filename, file_type, status,
		 total_rows, valid_rows, invalid_rows, committed_rows, mapping_json, error_summary,
		 created_at, updated_at, committed_at
		 FROM import_jobs WHERE id = $1 AND tenant_id = $2`, jobID, tenantID,
	))
}

func (r *ImportJobRepository) ListByTenant(ctx context.Context, tenantID uuid.UUID, params types.PaginationParams) ([]domain.ImportJob, int, error) {
	var total int
	r.db.QueryRow(ctx, `SELECT COUNT(*) FROM import_jobs WHERE tenant_id = $1`, tenantID).Scan(&total)

	rows, err := r.db.Query(ctx,
		`SELECT id, tenant_id, uploaded_by_user_id, import_type, source_filename, file_type, status,
		 total_rows, valid_rows, invalid_rows, committed_rows, mapping_json, error_summary,
		 created_at, updated_at, committed_at
		 FROM import_jobs WHERE tenant_id = $1 ORDER BY created_at DESC LIMIT $2 OFFSET $3`,
		tenantID, params.Limit(), params.Offset(),
	)
	if err != nil {
		return nil, 0, fmt.Errorf("list import jobs: %w", err)
	}
	defer rows.Close()

	return r.scanJobs(rows, total)
}

func (r *ImportJobRepository) ListAll(ctx context.Context, params types.PaginationParams) ([]domain.ImportJob, int, error) {
	var total int
	r.db.QueryRow(ctx, `SELECT COUNT(*) FROM import_jobs`).Scan(&total)

	rows, err := r.db.Query(ctx,
		`SELECT id, tenant_id, uploaded_by_user_id, import_type, source_filename, file_type, status,
		 total_rows, valid_rows, invalid_rows, committed_rows, mapping_json, error_summary,
		 created_at, updated_at, committed_at
		 FROM import_jobs ORDER BY created_at DESC LIMIT $1 OFFSET $2`,
		params.Limit(), params.Offset(),
	)
	if err != nil {
		return nil, 0, fmt.Errorf("list all import jobs: %w", err)
	}
	defer rows.Close()

	return r.scanJobs(rows, total)
}

// --- Rows ---

func (r *ImportJobRepository) CreateRow(ctx context.Context, row *domain.ImportJobRow) error {
	query := `INSERT INTO import_job_rows (id, import_job_id, row_number, raw_data_json, normalized_data_json, status, error_messages, created_at, updated_at)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9)`
	_, err := r.db.Exec(ctx, query,
		row.ID, row.ImportJobID, row.RowNumber, row.RawDataJSON, row.NormalizedDataJSON,
		row.Status, row.ErrorMessages, row.CreatedAt, row.UpdatedAt,
	)
	return err
}

func (r *ImportJobRepository) UpdateRowStatus(ctx context.Context, rowID uuid.UUID, status domain.ImportRowStatus) error {
	_, err := r.db.Exec(ctx, `UPDATE import_job_rows SET status = $1, updated_at = now() WHERE id = $2`, status, rowID)
	return err
}

func (r *ImportJobRepository) GetRows(ctx context.Context, jobID uuid.UUID, statusFilter string, params types.PaginationParams) ([]domain.ImportJobRow, int, error) {
	var total int
	if statusFilter != "" {
		r.db.QueryRow(ctx, `SELECT COUNT(*) FROM import_job_rows WHERE import_job_id = $1 AND status = $2`, jobID, statusFilter).Scan(&total)
	} else {
		r.db.QueryRow(ctx, `SELECT COUNT(*) FROM import_job_rows WHERE import_job_id = $1`, jobID).Scan(&total)
	}

	var queryStr string
	var args []any
	if statusFilter != "" {
		queryStr = `SELECT id, import_job_id, row_number, raw_data_json, normalized_data_json, status, error_messages, created_at, updated_at
			FROM import_job_rows WHERE import_job_id = $1 AND status = $2 ORDER BY row_number LIMIT $3 OFFSET $4`
		args = []any{jobID, statusFilter, params.Limit(), params.Offset()}
	} else {
		queryStr = `SELECT id, import_job_id, row_number, raw_data_json, normalized_data_json, status, error_messages, created_at, updated_at
			FROM import_job_rows WHERE import_job_id = $1 ORDER BY row_number LIMIT $2 OFFSET $3`
		args = []any{jobID, params.Limit(), params.Offset()}
	}

	rows, err := r.db.Query(ctx, queryStr, args...)
	if err != nil {
		return nil, 0, fmt.Errorf("list import rows: %w", err)
	}
	defer rows.Close()

	var results []domain.ImportJobRow
	for rows.Next() {
		var row domain.ImportJobRow
		if err := rows.Scan(&row.ID, &row.ImportJobID, &row.RowNumber, &row.RawDataJSON, &row.NormalizedDataJSON,
			&row.Status, &row.ErrorMessages, &row.CreatedAt, &row.UpdatedAt); err != nil {
			return nil, 0, fmt.Errorf("scan import row: %w", err)
		}
		results = append(results, row)
	}
	return results, total, nil
}

func (r *ImportJobRepository) GetValidRows(ctx context.Context, jobID uuid.UUID) ([]domain.ImportJobRow, error) {
	rows, err := r.db.Query(ctx,
		`SELECT id, import_job_id, row_number, raw_data_json, normalized_data_json, status, error_messages, created_at, updated_at
		 FROM import_job_rows WHERE import_job_id = $1 AND status = 'valid' ORDER BY row_number`, jobID,
	)
	if err != nil {
		return nil, fmt.Errorf("get valid rows: %w", err)
	}
	defer rows.Close()

	var results []domain.ImportJobRow
	for rows.Next() {
		var row domain.ImportJobRow
		if err := rows.Scan(&row.ID, &row.ImportJobID, &row.RowNumber, &row.RawDataJSON, &row.NormalizedDataJSON,
			&row.Status, &row.ErrorMessages, &row.CreatedAt, &row.UpdatedAt); err != nil {
			return nil, fmt.Errorf("scan valid row: %w", err)
		}
		results = append(results, row)
	}
	return results, nil
}

// --- helpers ---

func (r *ImportJobRepository) scanJob(row pgx.Row) (*domain.ImportJob, error) {
	var j domain.ImportJob
	err := row.Scan(
		&j.ID, &j.TenantID, &j.UploadedByUserID, &j.ImportType, &j.SourceFilename, &j.FileType,
		&j.Status, &j.TotalRows, &j.ValidRows, &j.InvalidRows, &j.CommittedRows,
		&j.MappingJSON, &j.ErrorSummary, &j.CreatedAt, &j.UpdatedAt, &j.CommittedAt,
	)
	if err != nil {
		if err == pgx.ErrNoRows {
			return nil, types.ErrNotFound
		}
		return nil, fmt.Errorf("scan import job: %w", err)
	}
	return &j, nil
}

func (r *ImportJobRepository) scanJobs(rows pgx.Rows, total int) ([]domain.ImportJob, int, error) {
	var results []domain.ImportJob
	for rows.Next() {
		var j domain.ImportJob
		if err := rows.Scan(
			&j.ID, &j.TenantID, &j.UploadedByUserID, &j.ImportType, &j.SourceFilename, &j.FileType,
			&j.Status, &j.TotalRows, &j.ValidRows, &j.InvalidRows, &j.CommittedRows,
			&j.MappingJSON, &j.ErrorSummary, &j.CreatedAt, &j.UpdatedAt, &j.CommittedAt,
		); err != nil {
			return nil, 0, fmt.Errorf("scan import job row: %w", err)
		}
		results = append(results, j)
	}
	return results, total, nil
}
