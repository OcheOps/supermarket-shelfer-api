package repository

import (
	"context"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/supermarket-shelfer/shelfer-api/internal/domain"
	"github.com/supermarket-shelfer/shelfer-api/internal/platform/db"
	"github.com/supermarket-shelfer/shelfer-api/internal/platform/timeutil"
	"github.com/supermarket-shelfer/shelfer-api/internal/types"
)

type WhatsAppRepository struct {
	db db.DBTX
}

func NewWhatsAppRepository(d db.DBTX) *WhatsAppRepository {
	return &WhatsAppRepository{db: d}
}

// --- Config ---

func (r *WhatsAppRepository) UpsertConfig(ctx context.Context, c *domain.WhatsAppConfig) error {
	query := `INSERT INTO whatsapp_configs (id, tenant_id, enabled, provider, business_phone_number_id, waba_id, access_token_encrypted, default_country_code, created_at, updated_at)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10)
		ON CONFLICT (tenant_id) DO UPDATE SET
			enabled = EXCLUDED.enabled, provider = EXCLUDED.provider,
			business_phone_number_id = EXCLUDED.business_phone_number_id,
			waba_id = EXCLUDED.waba_id, access_token_encrypted = EXCLUDED.access_token_encrypted,
			default_country_code = EXCLUDED.default_country_code, updated_at = EXCLUDED.updated_at`

	_, err := r.db.Exec(ctx, query,
		c.ID, c.TenantID, c.Enabled, c.Provider, c.BusinessPhoneNumberID,
		c.WabaID, c.AccessTokenEncrypted, c.DefaultCountryCode, c.CreatedAt, c.UpdatedAt,
	)
	return err
}

func (r *WhatsAppRepository) GetConfig(ctx context.Context, tenantID uuid.UUID) (*domain.WhatsAppConfig, error) {
	var c domain.WhatsAppConfig
	err := r.db.QueryRow(ctx,
		`SELECT id, tenant_id, enabled, provider, business_phone_number_id, waba_id, access_token_encrypted, default_country_code, created_at, updated_at
		 FROM whatsapp_configs WHERE tenant_id = $1`, tenantID,
	).Scan(&c.ID, &c.TenantID, &c.Enabled, &c.Provider, &c.BusinessPhoneNumberID,
		&c.WabaID, &c.AccessTokenEncrypted, &c.DefaultCountryCode, &c.CreatedAt, &c.UpdatedAt,
	)
	if err != nil {
		if err == pgx.ErrNoRows {
			return nil, nil
		}
		return nil, fmt.Errorf("get whatsapp config: %w", err)
	}
	return &c, nil
}

// --- Recipients ---

func (r *WhatsAppRepository) CreateRecipient(ctx context.Context, rec *domain.WhatsAppRecipient) error {
	query := `INSERT INTO whatsapp_recipients (id, tenant_id, label, phone_number, is_active,
		receives_daily_summary, receives_low_stock_alerts, receives_device_alerts, receives_subscription_alerts, created_at, updated_at)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11)`

	_, err := r.db.Exec(ctx, query,
		rec.ID, rec.TenantID, rec.Label, rec.PhoneNumber, rec.IsActive,
		rec.ReceivesDailySummary, rec.ReceivesLowStockAlerts, rec.ReceivesDeviceAlerts,
		rec.ReceivesSubscriptionAlerts, rec.CreatedAt, rec.UpdatedAt,
	)
	return err
}

func (r *WhatsAppRepository) UpdateRecipient(ctx context.Context, rec *domain.WhatsAppRecipient) error {
	query := `UPDATE whatsapp_recipients SET label=$1, phone_number=$2, is_active=$3,
		receives_daily_summary=$4, receives_low_stock_alerts=$5, receives_device_alerts=$6,
		receives_subscription_alerts=$7, updated_at=$8
		WHERE id=$9 AND tenant_id=$10`

	result, err := r.db.Exec(ctx, query,
		rec.Label, rec.PhoneNumber, rec.IsActive,
		rec.ReceivesDailySummary, rec.ReceivesLowStockAlerts, rec.ReceivesDeviceAlerts,
		rec.ReceivesSubscriptionAlerts, rec.UpdatedAt, rec.ID, rec.TenantID,
	)
	if err != nil {
		return err
	}
	if result.RowsAffected() == 0 {
		return types.ErrNotFound
	}
	return nil
}

func (r *WhatsAppRepository) DeactivateRecipient(ctx context.Context, tenantID, recipientID uuid.UUID) error {
	result, err := r.db.Exec(ctx,
		`UPDATE whatsapp_recipients SET is_active = false, updated_at = $1 WHERE id = $2 AND tenant_id = $3`,
		timeutil.Now(), recipientID, tenantID,
	)
	if err != nil {
		return err
	}
	if result.RowsAffected() == 0 {
		return types.ErrNotFound
	}
	return nil
}

func (r *WhatsAppRepository) GetRecipientByID(ctx context.Context, tenantID, id uuid.UUID) (*domain.WhatsAppRecipient, error) {
	var rec domain.WhatsAppRecipient
	err := r.db.QueryRow(ctx,
		`SELECT id, tenant_id, label, phone_number, is_active,
			receives_daily_summary, receives_low_stock_alerts, receives_device_alerts, receives_subscription_alerts,
			created_at, updated_at
		 FROM whatsapp_recipients WHERE id = $1 AND tenant_id = $2`, id, tenantID,
	).Scan(&rec.ID, &rec.TenantID, &rec.Label, &rec.PhoneNumber, &rec.IsActive,
		&rec.ReceivesDailySummary, &rec.ReceivesLowStockAlerts, &rec.ReceivesDeviceAlerts,
		&rec.ReceivesSubscriptionAlerts, &rec.CreatedAt, &rec.UpdatedAt,
	)
	if err != nil {
		if err == pgx.ErrNoRows {
			return nil, types.ErrNotFound
		}
		return nil, err
	}
	return &rec, nil
}

func (r *WhatsAppRepository) ListRecipients(ctx context.Context, tenantID uuid.UUID) ([]domain.WhatsAppRecipient, error) {
	rows, err := r.db.Query(ctx,
		`SELECT id, tenant_id, label, phone_number, is_active,
			receives_daily_summary, receives_low_stock_alerts, receives_device_alerts, receives_subscription_alerts,
			created_at, updated_at
		 FROM whatsapp_recipients WHERE tenant_id = $1 ORDER BY created_at`, tenantID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var results []domain.WhatsAppRecipient
	for rows.Next() {
		var rec domain.WhatsAppRecipient
		if err := rows.Scan(&rec.ID, &rec.TenantID, &rec.Label, &rec.PhoneNumber, &rec.IsActive,
			&rec.ReceivesDailySummary, &rec.ReceivesLowStockAlerts, &rec.ReceivesDeviceAlerts,
			&rec.ReceivesSubscriptionAlerts, &rec.CreatedAt, &rec.UpdatedAt,
		); err != nil {
			return nil, err
		}
		results = append(results, rec)
	}
	return results, nil
}

// --- Report Settings ---

func (r *WhatsAppRepository) UpsertReportSettings(ctx context.Context, s *domain.WhatsAppReportSettings) error {
	query := `INSERT INTO whatsapp_report_settings (id, tenant_id, daily_summary_enabled, daily_summary_time,
		low_stock_alerts_enabled, device_alerts_enabled, subscription_alerts_enabled, created_at, updated_at)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9)
		ON CONFLICT (tenant_id) DO UPDATE SET
			daily_summary_enabled = EXCLUDED.daily_summary_enabled, daily_summary_time = EXCLUDED.daily_summary_time,
			low_stock_alerts_enabled = EXCLUDED.low_stock_alerts_enabled,
			device_alerts_enabled = EXCLUDED.device_alerts_enabled,
			subscription_alerts_enabled = EXCLUDED.subscription_alerts_enabled,
			updated_at = EXCLUDED.updated_at`

	_, err := r.db.Exec(ctx, query,
		s.ID, s.TenantID, s.DailySummaryEnabled, s.DailySummaryTime,
		s.LowStockAlertsEnabled, s.DeviceAlertsEnabled, s.SubscriptionAlertsEnabled,
		s.CreatedAt, s.UpdatedAt,
	)
	return err
}

func (r *WhatsAppRepository) GetReportSettings(ctx context.Context, tenantID uuid.UUID) (*domain.WhatsAppReportSettings, error) {
	var s domain.WhatsAppReportSettings
	err := r.db.QueryRow(ctx,
		`SELECT id, tenant_id, daily_summary_enabled, daily_summary_time, low_stock_alerts_enabled, device_alerts_enabled, subscription_alerts_enabled, created_at, updated_at
		 FROM whatsapp_report_settings WHERE tenant_id = $1`, tenantID,
	).Scan(&s.ID, &s.TenantID, &s.DailySummaryEnabled, &s.DailySummaryTime,
		&s.LowStockAlertsEnabled, &s.DeviceAlertsEnabled, &s.SubscriptionAlertsEnabled,
		&s.CreatedAt, &s.UpdatedAt,
	)
	if err != nil {
		if err == pgx.ErrNoRows {
			return nil, nil
		}
		return nil, err
	}
	return &s, nil
}

// --- Outbound Messages ---

func (r *WhatsAppRepository) CreateOutboundMessage(ctx context.Context, m *domain.OutboundMessage) error {
	query := `INSERT INTO outbound_messages (id, tenant_id, channel, message_type, recipient_phone, payload_json, provider, provider_message_id, status, error_message, created_at, sent_at)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12)`

	_, err := r.db.Exec(ctx, query,
		m.ID, m.TenantID, m.Channel, m.MessageType, m.RecipientPhone, m.PayloadJSON,
		m.Provider, m.ProviderMessageID, m.Status, m.ErrorMessage, m.CreatedAt, m.SentAt,
	)
	return err
}

func (r *WhatsAppRepository) ListOutboundMessages(ctx context.Context, tenantID *uuid.UUID, statusFilter string, params types.PaginationParams) ([]domain.OutboundMessage, int, error) {
	where := "WHERE 1=1"
	args := []any{}
	n := 1

	if tenantID != nil {
		where += fmt.Sprintf(` AND tenant_id = $%d`, n)
		args = append(args, *tenantID)
		n++
	}
	if statusFilter != "" {
		where += fmt.Sprintf(` AND status = $%d`, n)
		args = append(args, statusFilter)
		n++
	}

	var total int
	r.db.QueryRow(ctx, `SELECT COUNT(*) FROM outbound_messages `+where, args...).Scan(&total)

	q := fmt.Sprintf(`SELECT id, tenant_id, channel, message_type, recipient_phone, payload_json, provider, provider_message_id, status, error_message, created_at, sent_at
		FROM outbound_messages %s ORDER BY created_at DESC LIMIT $%d OFFSET $%d`, where, n, n+1)
	listArgs := append(args, params.Limit(), params.Offset())

	rows, err := r.db.Query(ctx, q, listArgs...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	var results []domain.OutboundMessage
	for rows.Next() {
		var m domain.OutboundMessage
		if err := rows.Scan(&m.ID, &m.TenantID, &m.Channel, &m.MessageType, &m.RecipientPhone,
			&m.PayloadJSON, &m.Provider, &m.ProviderMessageID, &m.Status, &m.ErrorMessage,
			&m.CreatedAt, &m.SentAt,
		); err != nil {
			return nil, 0, err
		}
		results = append(results, m)
	}
	return results, total, nil
}

// --- Admin ---

func (r *WhatsAppRepository) ListConfigs(ctx context.Context, params types.PaginationParams) ([]domain.WhatsAppConfig, int, error) {
	var total int
	r.db.QueryRow(ctx, `SELECT COUNT(*) FROM whatsapp_configs`).Scan(&total)

	rows, err := r.db.Query(ctx,
		`SELECT id, tenant_id, enabled, provider, business_phone_number_id, waba_id, '', default_country_code, created_at, updated_at
		 FROM whatsapp_configs ORDER BY created_at DESC LIMIT $1 OFFSET $2`, params.Limit(), params.Offset(),
	)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	var results []domain.WhatsAppConfig
	for rows.Next() {
		var c domain.WhatsAppConfig
		if err := rows.Scan(&c.ID, &c.TenantID, &c.Enabled, &c.Provider, &c.BusinessPhoneNumberID,
			&c.WabaID, &c.AccessTokenEncrypted, &c.DefaultCountryCode, &c.CreatedAt, &c.UpdatedAt,
		); err != nil {
			return nil, 0, err
		}
		results = append(results, c)
	}
	return results, total, nil
}
