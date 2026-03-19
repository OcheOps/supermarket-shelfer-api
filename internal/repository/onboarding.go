package repository

import (
	"context"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/supermarket-shelfer/shelfer-api/internal/domain"
	"github.com/supermarket-shelfer/shelfer-api/internal/platform/db"
)

type OnboardingRepository struct {
	db db.DBTX
}

func NewOnboardingRepository(d db.DBTX) *OnboardingRepository {
	return &OnboardingRepository{db: d}
}

// --- Business Profile ---

func (r *OnboardingRepository) UpsertBusinessProfile(ctx context.Context, bp *domain.BusinessProfile) error {
	query := `INSERT INTO business_profiles
		(id, tenant_id, business_name, business_type, phone, email, country, state, city, address, timezone, currency, created_at, updated_at)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14)
		ON CONFLICT (tenant_id) DO UPDATE SET
			business_name = EXCLUDED.business_name,
			business_type = EXCLUDED.business_type,
			phone = EXCLUDED.phone,
			email = EXCLUDED.email,
			country = EXCLUDED.country,
			state = EXCLUDED.state,
			city = EXCLUDED.city,
			address = EXCLUDED.address,
			timezone = EXCLUDED.timezone,
			currency = EXCLUDED.currency,
			updated_at = EXCLUDED.updated_at`

	_, err := r.db.Exec(ctx, query,
		bp.ID, bp.TenantID, bp.BusinessName, bp.BusinessType,
		bp.Phone, bp.Email, bp.Country, bp.State, bp.City, bp.Address,
		bp.Timezone, bp.Currency, bp.CreatedAt, bp.UpdatedAt,
	)
	if err != nil {
		return fmt.Errorf("upsert business profile: %w", err)
	}
	return nil
}

func (r *OnboardingRepository) GetBusinessProfile(ctx context.Context, tenantID uuid.UUID) (*domain.BusinessProfile, error) {
	var bp domain.BusinessProfile
	err := r.db.QueryRow(ctx,
		`SELECT id, tenant_id, business_name, business_type, phone, email, country, state, city, address, timezone, currency, created_at, updated_at
		 FROM business_profiles WHERE tenant_id = $1`, tenantID,
	).Scan(
		&bp.ID, &bp.TenantID, &bp.BusinessName, &bp.BusinessType,
		&bp.Phone, &bp.Email, &bp.Country, &bp.State, &bp.City, &bp.Address,
		&bp.Timezone, &bp.Currency, &bp.CreatedAt, &bp.UpdatedAt,
	)
	if err != nil {
		if err == pgx.ErrNoRows {
			return nil, nil // No profile yet is valid
		}
		return nil, fmt.Errorf("get business profile: %w", err)
	}
	return &bp, nil
}

// --- Onboarding State ---

func (r *OnboardingRepository) UpsertOnboardingState(ctx context.Context, s *domain.OnboardingState) error {
	query := `INSERT INTO onboarding_states
		(id, tenant_id, status, current_step, progress_percent, completed_at, created_at, updated_at)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8)
		ON CONFLICT (tenant_id) DO UPDATE SET
			status = EXCLUDED.status,
			current_step = EXCLUDED.current_step,
			progress_percent = EXCLUDED.progress_percent,
			completed_at = EXCLUDED.completed_at,
			updated_at = EXCLUDED.updated_at`

	_, err := r.db.Exec(ctx, query,
		s.ID, s.TenantID, s.Status, s.CurrentStep,
		s.ProgressPercent, s.CompletedAt, s.CreatedAt, s.UpdatedAt,
	)
	if err != nil {
		return fmt.Errorf("upsert onboarding state: %w", err)
	}
	return nil
}

func (r *OnboardingRepository) GetOnboardingState(ctx context.Context, tenantID uuid.UUID) (*domain.OnboardingState, error) {
	var s domain.OnboardingState
	err := r.db.QueryRow(ctx,
		`SELECT id, tenant_id, status, current_step, progress_percent, completed_at, created_at, updated_at
		 FROM onboarding_states WHERE tenant_id = $1`, tenantID,
	).Scan(&s.ID, &s.TenantID, &s.Status, &s.CurrentStep, &s.ProgressPercent, &s.CompletedAt, &s.CreatedAt, &s.UpdatedAt)
	if err != nil {
		if err == pgx.ErrNoRows {
			return nil, nil
		}
		return nil, fmt.Errorf("get onboarding state: %w", err)
	}
	return &s, nil
}

// --- Checklist Items ---

func (r *OnboardingRepository) UpsertChecklistItem(ctx context.Context, item *domain.ChecklistItem) error {
	query := `INSERT INTO onboarding_checklist_items
		(id, tenant_id, item_key, status, completed_at, metadata_json, created_at, updated_at)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8)
		ON CONFLICT (tenant_id, item_key) DO UPDATE SET
			status = EXCLUDED.status,
			completed_at = EXCLUDED.completed_at,
			metadata_json = EXCLUDED.metadata_json,
			updated_at = EXCLUDED.updated_at`

	_, err := r.db.Exec(ctx, query,
		item.ID, item.TenantID, item.ItemKey, item.Status,
		item.CompletedAt, item.MetadataJSON, item.CreatedAt, item.UpdatedAt,
	)
	if err != nil {
		return fmt.Errorf("upsert checklist item: %w", err)
	}
	return nil
}

func (r *OnboardingRepository) GetChecklistItems(ctx context.Context, tenantID uuid.UUID) ([]domain.ChecklistItem, error) {
	rows, err := r.db.Query(ctx,
		`SELECT id, tenant_id, item_key, status, completed_at, metadata_json, created_at, updated_at
		 FROM onboarding_checklist_items WHERE tenant_id = $1 ORDER BY created_at`, tenantID,
	)
	if err != nil {
		return nil, fmt.Errorf("list checklist items: %w", err)
	}
	defer rows.Close()

	var items []domain.ChecklistItem
	for rows.Next() {
		var item domain.ChecklistItem
		if err := rows.Scan(&item.ID, &item.TenantID, &item.ItemKey, &item.Status, &item.CompletedAt, &item.MetadataJSON, &item.CreatedAt, &item.UpdatedAt); err != nil {
			return nil, fmt.Errorf("scan checklist item: %w", err)
		}
		items = append(items, item)
	}
	return items, nil
}

// --- Fact queries for recalculation ---

type TenantFacts struct {
	HasBusinessProfile bool
	BranchCount        int
	ProductCount       int
	HasOpeningStock    bool
	CashierCount       int
	DeviceCount        int
	HasWhatsApp        bool
}

func (r *OnboardingRepository) GetTenantFacts(ctx context.Context, tenantID uuid.UUID) (*TenantFacts, error) {
	f := &TenantFacts{}

	r.db.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM business_profiles WHERE tenant_id = $1)`, tenantID).Scan(&f.HasBusinessProfile)
	r.db.QueryRow(ctx, `SELECT COUNT(*) FROM branches WHERE tenant_id = $1 AND is_active = true`, tenantID).Scan(&f.BranchCount)
	r.db.QueryRow(ctx, `SELECT COUNT(*) FROM products WHERE tenant_id = $1 AND is_active = true`, tenantID).Scan(&f.ProductCount)
	r.db.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM branch_inventory WHERE tenant_id = $1 AND quantity_on_hand > 0)`, tenantID).Scan(&f.HasOpeningStock)
	r.db.QueryRow(ctx, `SELECT COUNT(*) FROM users WHERE tenant_id = $1 AND is_active = true AND role = 'cashier'`, tenantID).Scan(&f.CashierCount)
	r.db.QueryRow(ctx, `SELECT COUNT(*) FROM devices WHERE tenant_id = $1 AND is_active = true`, tenantID).Scan(&f.DeviceCount)
	r.db.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM whatsapp_configs WHERE tenant_id = $1 AND enabled = true)`, tenantID).Scan(&f.HasWhatsApp)

	return f, nil
}

// --- Admin summary ---

type OnboardingSummaryRow struct {
	NotStarted int `json:"not_started"`
	InProgress int `json:"in_progress"`
	Completed  int `json:"completed"`
}

func (r *OnboardingRepository) GetAdminSummary(ctx context.Context) (*OnboardingSummaryRow, error) {
	s := &OnboardingSummaryRow{}

	// Count tenants by onboarding status. Tenants without a row are not_started.
	var withState int
	r.db.QueryRow(ctx, `SELECT COUNT(*) FROM onboarding_states WHERE status = 'in_progress'`).Scan(&s.InProgress)
	r.db.QueryRow(ctx, `SELECT COUNT(*) FROM onboarding_states WHERE status = 'completed'`).Scan(&s.Completed)
	r.db.QueryRow(ctx, `SELECT COUNT(*) FROM onboarding_states`).Scan(&withState)

	var totalTenants int
	r.db.QueryRow(ctx, `SELECT COUNT(*) FROM tenants`).Scan(&totalTenants)
	s.NotStarted = totalTenants - withState + func() int {
		var ns int
		r.db.QueryRow(ctx, `SELECT COUNT(*) FROM onboarding_states WHERE status = 'not_started'`).Scan(&ns)
		return ns
	}()

	return s, nil
}

func (r *OnboardingRepository) GetOnboardingStateForAdmin(ctx context.Context, tenantID uuid.UUID) (*domain.OnboardingState, error) {
	return r.GetOnboardingState(ctx, tenantID)
}

func (r *OnboardingRepository) HasBusinessProfile(ctx context.Context, tenantID uuid.UUID) (bool, error) {
	var exists bool
	err := r.db.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM business_profiles WHERE tenant_id = $1)`, tenantID).Scan(&exists)
	return exists, err
}
