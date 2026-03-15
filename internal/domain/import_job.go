package domain

import (
	"encoding/json"
	"time"

	"github.com/google/uuid"
)

type ImportJobStatus string

const (
	ImportUploaded     ImportJobStatus = "uploaded"
	ImportParsed       ImportJobStatus = "parsed"
	ImportValidated    ImportJobStatus = "validated"
	ImportPreviewReady ImportJobStatus = "preview_ready"
	ImportCommitted    ImportJobStatus = "committed"
	ImportFailed       ImportJobStatus = "failed"
)

type ImportJob struct {
	ID               uuid.UUID       `json:"id"`
	TenantID         uuid.UUID       `json:"tenant_id"`
	UploadedByUserID uuid.UUID       `json:"uploaded_by_user_id"`
	ImportType       string          `json:"import_type"`
	SourceFilename   string          `json:"source_filename"`
	FileType         string          `json:"file_type"`
	Status           ImportJobStatus `json:"status"`
	TotalRows        int             `json:"total_rows"`
	ValidRows        int             `json:"valid_rows"`
	InvalidRows      int             `json:"invalid_rows"`
	CommittedRows    int             `json:"committed_rows"`
	MappingJSON      json.RawMessage `json:"mapping"`
	ErrorSummary     json.RawMessage `json:"error_summary"`
	CreatedAt        time.Time       `json:"created_at"`
	UpdatedAt        time.Time       `json:"updated_at"`
	CommittedAt      *time.Time      `json:"committed_at"`
}

type ImportRowStatus string

const (
	RowValid    ImportRowStatus = "valid"
	RowInvalid  ImportRowStatus = "invalid"
	RowSkipped  ImportRowStatus = "skipped"
	RowImported ImportRowStatus = "imported"
)

type ImportJobRow struct {
	ID                 uuid.UUID       `json:"id"`
	ImportJobID        uuid.UUID       `json:"import_job_id"`
	RowNumber          int             `json:"row_number"`
	RawDataJSON        json.RawMessage `json:"raw_data"`
	NormalizedDataJSON json.RawMessage `json:"normalized_data"`
	Status             ImportRowStatus `json:"status"`
	ErrorMessages      json.RawMessage `json:"error_messages"`
	CreatedAt          time.Time       `json:"created_at"`
	UpdatedAt          time.Time       `json:"updated_at"`
}

// NormalizedProduct is the parsed product data after column mapping.
type NormalizedProduct struct {
	Name         string  `json:"name"`
	SKU          string  `json:"sku"`
	Barcode      string  `json:"barcode"`
	Category     string  `json:"category"`
	BasePrice    float64 `json:"base_price"`
	CostPrice    float64 `json:"cost_price"`
	ReorderLevel int     `json:"reorder_level"`
	OpeningStock int     `json:"opening_stock"`
	BranchCode   string  `json:"branch_code"`
}

// ColumnMapping maps file header -> logical field name.
type ColumnMapping map[string]string
