package service

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"

	"github.com/google/uuid"
	"github.com/supermarket-shelfer/shelfer-api/internal/domain"
	waprovider "github.com/supermarket-shelfer/shelfer-api/internal/integrations/whatsapp"
	"github.com/supermarket-shelfer/shelfer-api/internal/platform/id"
	"github.com/supermarket-shelfer/shelfer-api/internal/platform/timeutil"
	"github.com/supermarket-shelfer/shelfer-api/internal/repository"
	"github.com/supermarket-shelfer/shelfer-api/internal/types"
)

var (
	ErrWhatsAppNotConfigured = fmt.Errorf("%w: WhatsApp is not configured for this tenant", types.ErrInvalidInput)
	ErrWhatsAppProviderDown  = fmt.Errorf("%w: WhatsApp provider is not available", types.ErrInvalidInput)
)

type WhatsAppService struct {
	repo     *repository.WhatsAppRepository
	provider waprovider.Provider
	audit    *AuditService
	log      *slog.Logger
}

func NewWhatsAppService(
	repo *repository.WhatsAppRepository,
	provider waprovider.Provider,
	audit *AuditService,
	log *slog.Logger,
) *WhatsAppService {
	return &WhatsAppService{repo: repo, provider: provider, audit: audit, log: log}
}

// --- Full config summary ---

type WhatsAppSummary struct {
	Config     *domain.WhatsAppConfig          `json:"config"`
	Settings   *domain.WhatsAppReportSettings  `json:"settings"`
	Recipients []domain.WhatsAppRecipient      `json:"recipients"`
}

func (s *WhatsAppService) GetSummary(ctx context.Context, tenantID uuid.UUID) (*WhatsAppSummary, error) {
	cfg, _ := s.repo.GetConfig(ctx, tenantID)
	settings, _ := s.repo.GetReportSettings(ctx, tenantID)
	recipients, _ := s.repo.ListRecipients(ctx, tenantID)
	if recipients == nil {
		recipients = []domain.WhatsAppRecipient{}
	}

	return &WhatsAppSummary{
		Config:     cfg,
		Settings:   settings,
		Recipients: recipients,
	}, nil
}

// --- Config ---

type UpdateConfigInput struct {
	TenantID              uuid.UUID `json:"-"`
	ActorID               uuid.UUID `json:"-"`
	Enabled               bool      `json:"enabled"`
	Provider              string    `json:"provider"`
	BusinessPhoneNumberID string    `json:"business_phone_number_id"`
	WabaID                string    `json:"waba_id"`
	AccessToken           string    `json:"access_token"`
	DefaultCountryCode    string    `json:"default_country_code"`
}

func (s *WhatsAppService) UpdateConfig(ctx context.Context, req UpdateConfigInput) (*domain.WhatsAppConfig, error) {
	now := timeutil.Now()
	provider := req.Provider
	if provider == "" {
		provider = "meta"
	}
	countryCode := req.DefaultCountryCode
	if countryCode == "" {
		countryCode = "+234"
	}

	cfg := &domain.WhatsAppConfig{
		ID: id.New(), TenantID: req.TenantID, Enabled: req.Enabled, Provider: provider,
		BusinessPhoneNumberID: req.BusinessPhoneNumberID, WabaID: req.WabaID,
		AccessTokenEncrypted: req.AccessToken, // In production, encrypt before storing
		DefaultCountryCode: countryCode, CreatedAt: now, UpdatedAt: now,
	}

	if err := s.repo.UpsertConfig(ctx, cfg); err != nil {
		return nil, fmt.Errorf("upsert config: %w", err)
	}

	s.audit.Record(ctx, req.TenantID, req.ActorID, "whatsapp.config_updated", "whatsapp_config", cfg.ID.String(), nil)
	s.log.Info("whatsapp config updated", "tenant_id", req.TenantID, "enabled", req.Enabled)
	return cfg, nil
}

// --- Recipients ---

type AddRecipientInput struct {
	TenantID                   uuid.UUID `json:"-"`
	ActorID                    uuid.UUID `json:"-"`
	Label                      string    `json:"label"`
	PhoneNumber                string    `json:"phone_number"`
	ReceivesDailySummary       bool      `json:"receives_daily_summary"`
	ReceivesLowStockAlerts     bool      `json:"receives_low_stock_alerts"`
	ReceivesDeviceAlerts       bool      `json:"receives_device_alerts"`
	ReceivesSubscriptionAlerts bool      `json:"receives_subscription_alerts"`
}

func (s *WhatsAppService) AddRecipient(ctx context.Context, req AddRecipientInput) (*domain.WhatsAppRecipient, error) {
	if req.PhoneNumber == "" {
		return nil, fmt.Errorf("%w: phone_number is required", types.ErrInvalidInput)
	}

	now := timeutil.Now()
	rec := &domain.WhatsAppRecipient{
		ID: id.New(), TenantID: req.TenantID, Label: req.Label, PhoneNumber: req.PhoneNumber,
		IsActive: true, ReceivesDailySummary: req.ReceivesDailySummary,
		ReceivesLowStockAlerts: req.ReceivesLowStockAlerts, ReceivesDeviceAlerts: req.ReceivesDeviceAlerts,
		ReceivesSubscriptionAlerts: req.ReceivesSubscriptionAlerts, CreatedAt: now, UpdatedAt: now,
	}

	if err := s.repo.CreateRecipient(ctx, rec); err != nil {
		return nil, fmt.Errorf("create recipient: %w", err)
	}

	s.audit.Record(ctx, req.TenantID, req.ActorID, "whatsapp.recipient_added", "whatsapp_recipient", rec.ID.String(), nil)
	return rec, nil
}

func (s *WhatsAppService) ListRecipients(ctx context.Context, tenantID uuid.UUID) ([]domain.WhatsAppRecipient, error) {
	return s.repo.ListRecipients(ctx, tenantID)
}

type UpdateRecipientInput struct {
	TenantID                   uuid.UUID `json:"-"`
	ActorID                    uuid.UUID `json:"-"`
	RecipientID                uuid.UUID `json:"-"`
	Label                      string    `json:"label"`
	PhoneNumber                string    `json:"phone_number"`
	ReceivesDailySummary       bool      `json:"receives_daily_summary"`
	ReceivesLowStockAlerts     bool      `json:"receives_low_stock_alerts"`
	ReceivesDeviceAlerts       bool      `json:"receives_device_alerts"`
	ReceivesSubscriptionAlerts bool      `json:"receives_subscription_alerts"`
}

func (s *WhatsAppService) UpdateRecipient(ctx context.Context, req UpdateRecipientInput) (*domain.WhatsAppRecipient, error) {
	rec, err := s.repo.GetRecipientByID(ctx, req.TenantID, req.RecipientID)
	if err != nil {
		return nil, err
	}

	rec.Label = req.Label
	rec.PhoneNumber = req.PhoneNumber
	rec.ReceivesDailySummary = req.ReceivesDailySummary
	rec.ReceivesLowStockAlerts = req.ReceivesLowStockAlerts
	rec.ReceivesDeviceAlerts = req.ReceivesDeviceAlerts
	rec.ReceivesSubscriptionAlerts = req.ReceivesSubscriptionAlerts
	rec.UpdatedAt = timeutil.Now()

	if err := s.repo.UpdateRecipient(ctx, rec); err != nil {
		return nil, err
	}

	s.audit.Record(ctx, req.TenantID, req.ActorID, "whatsapp.recipient_updated", "whatsapp_recipient", rec.ID.String(), nil)
	return rec, nil
}

func (s *WhatsAppService) DeactivateRecipient(ctx context.Context, tenantID, actorID, recipientID uuid.UUID) error {
	if err := s.repo.DeactivateRecipient(ctx, tenantID, recipientID); err != nil {
		return err
	}
	s.audit.Record(ctx, tenantID, actorID, "whatsapp.recipient_deactivated", "whatsapp_recipient", recipientID.String(), nil)
	return nil
}

// --- Report Settings ---

type UpdateReportSettingsInput struct {
	TenantID                 uuid.UUID `json:"-"`
	ActorID                  uuid.UUID `json:"-"`
	DailySummaryEnabled      bool      `json:"daily_summary_enabled"`
	DailySummaryTime         *string   `json:"daily_summary_time"`
	LowStockAlertsEnabled   bool      `json:"low_stock_alerts_enabled"`
	DeviceAlertsEnabled      bool      `json:"device_alerts_enabled"`
	SubscriptionAlertsEnabled bool     `json:"subscription_alerts_enabled"`
}

func (s *WhatsAppService) UpdateReportSettings(ctx context.Context, req UpdateReportSettingsInput) (*domain.WhatsAppReportSettings, error) {
	now := timeutil.Now()

	settings := &domain.WhatsAppReportSettings{
		ID: id.New(), TenantID: req.TenantID,
		DailySummaryEnabled: req.DailySummaryEnabled, DailySummaryTime: req.DailySummaryTime,
		LowStockAlertsEnabled: req.LowStockAlertsEnabled, DeviceAlertsEnabled: req.DeviceAlertsEnabled,
		SubscriptionAlertsEnabled: req.SubscriptionAlertsEnabled, CreatedAt: now, UpdatedAt: now,
	}

	if err := s.repo.UpsertReportSettings(ctx, settings); err != nil {
		return nil, fmt.Errorf("upsert report settings: %w", err)
	}

	s.audit.Record(ctx, req.TenantID, req.ActorID, "whatsapp.report_settings_updated", "whatsapp_report_settings", settings.ID.String(), nil)
	return settings, nil
}

// --- Test Send ---

type TestSendInput struct {
	TenantID    uuid.UUID `json:"-"`
	ActorID     uuid.UUID `json:"-"`
	RecipientID uuid.UUID `json:"recipient_id"`
}

func (s *WhatsAppService) TestSend(ctx context.Context, req TestSendInput) (*domain.OutboundMessage, error) {
	cfg, err := s.repo.GetConfig(ctx, req.TenantID)
	if err != nil || cfg == nil || !cfg.Enabled {
		return nil, ErrWhatsAppNotConfigured
	}

	rec, err := s.repo.GetRecipientByID(ctx, req.TenantID, req.RecipientID)
	if err != nil {
		return nil, err
	}

	body := "Hello from Shelfer OS! This is a test message to confirm your WhatsApp notifications are working."
	payload, _ := json.Marshal(map[string]string{"body": body})

	now := timeutil.Now()
	msg := &domain.OutboundMessage{
		ID: id.New(), TenantID: req.TenantID, Channel: "whatsapp",
		MessageType: domain.MsgTestMessage, RecipientPhone: rec.PhoneNumber,
		PayloadJSON: payload, Provider: s.provider.Name(), Status: "pending",
		CreatedAt: now,
	}

	// Attempt send
	providerMsgID, sendErr := s.provider.SendText(ctx, rec.PhoneNumber, body)
	if sendErr != nil {
		msg.Status = "failed"
		msg.ErrorMessage = sendErr.Error()
		s.log.Error("whatsapp test send failed", "error", sendErr, "phone", rec.PhoneNumber)
	} else {
		msg.Status = "sent"
		msg.ProviderMessageID = providerMsgID
		msg.SentAt = &now
	}

	s.repo.CreateOutboundMessage(ctx, msg)
	return msg, nil
}

// --- Send Summary Now ---

type SendSummaryResult struct {
	Status  string `json:"status"`
	Message string `json:"message"`
	Sent    int    `json:"sent"`
}

func (s *WhatsAppService) SendSummaryNow(ctx context.Context, tenantID uuid.UUID, summaryText string) (*SendSummaryResult, error) {
	cfg, _ := s.repo.GetConfig(ctx, tenantID)
	if cfg == nil || !cfg.Enabled {
		return &SendSummaryResult{Status: "skipped", Message: "WhatsApp not enabled"}, nil
	}

	recipients, _ := s.repo.ListRecipients(ctx, tenantID)
	sent := 0
	for _, rec := range recipients {
		if !rec.IsActive || !rec.ReceivesDailySummary { continue }
		_, err := s.provider.SendText(ctx, rec.PhoneNumber, summaryText)
		if err == nil { sent++ }
	}

	return &SendSummaryResult{Status: "sent", Message: fmt.Sprintf("Summary sent to %d recipients", sent), Sent: sent}, nil
}

// --- Admin ---

func (s *WhatsAppService) AdminListConfigs(ctx context.Context, params types.PaginationParams) ([]domain.WhatsAppConfig, int, error) {
	return s.repo.ListConfigs(ctx, params)
}

func (s *WhatsAppService) AdminListMessages(ctx context.Context, tenantID *uuid.UUID, statusFilter string, params types.PaginationParams) ([]domain.OutboundMessage, int, error) {
	return s.repo.ListOutboundMessages(ctx, tenantID, statusFilter, params)
}
