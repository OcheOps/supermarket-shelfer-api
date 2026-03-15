CREATE TABLE import_jobs (
    id UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    tenant_id UUID NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    uploaded_by_user_id UUID NOT NULL REFERENCES users(id),
    import_type VARCHAR(50) NOT NULL DEFAULT 'product_catalog',
    source_filename VARCHAR(500) NOT NULL,
    file_type VARCHAR(10) NOT NULL,
    status VARCHAR(50) NOT NULL DEFAULT 'uploaded',
    total_rows INT NOT NULL DEFAULT 0,
    valid_rows INT NOT NULL DEFAULT 0,
    invalid_rows INT NOT NULL DEFAULT 0,
    committed_rows INT NOT NULL DEFAULT 0,
    mapping_json JSONB NOT NULL DEFAULT '{}',
    error_summary JSONB NOT NULL DEFAULT '{}',
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    committed_at TIMESTAMPTZ,
    CONSTRAINT import_jobs_status_check CHECK (status IN ('uploaded', 'parsed', 'validated', 'preview_ready', 'committed', 'failed')),
    CONSTRAINT import_jobs_file_type_check CHECK (file_type IN ('csv', 'xlsx'))
);

CREATE INDEX idx_import_jobs_tenant_id ON import_jobs(tenant_id);
CREATE INDEX idx_import_jobs_status ON import_jobs(status);

CREATE TABLE import_job_rows (
    id UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    import_job_id UUID NOT NULL REFERENCES import_jobs(id) ON DELETE CASCADE,
    row_number INT NOT NULL,
    raw_data_json JSONB NOT NULL DEFAULT '{}',
    normalized_data_json JSONB NOT NULL DEFAULT '{}',
    status VARCHAR(50) NOT NULL DEFAULT 'valid',
    error_messages JSONB NOT NULL DEFAULT '[]',
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT import_rows_status_check CHECK (status IN ('valid', 'invalid', 'skipped', 'imported'))
);

CREATE INDEX idx_import_job_rows_job_id ON import_job_rows(import_job_id);
CREATE INDEX idx_import_job_rows_job_status ON import_job_rows(import_job_id, status);
