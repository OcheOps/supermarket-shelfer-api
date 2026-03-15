package domain

import (
	"encoding/json"
	"time"

	"github.com/google/uuid"
)

type WhatsAppConfig struct {
	ID                    uuid.UUID `json:"id"`
	TenantID              uuid.UUID `json:"tenant_id"`
	Enabled               bool      `json:"enabled"`
	Provider              string    `json:"provider"`
	BusinessPhoneNumberID string    `json:"business_phone_number_id"`
	WabaID                string    `json:"waba_id"`
	AccessTokenEncrypted  string    `json:"-"` // never expose in API responses
	DefaultCountryCode    string    `json:"default_country_code"`
	CreatedAt             time.Time `json:"created_at"`
	UpdatedAt             time.Time `json:"updated_at"`
}

type WhatsAppRecipient struct {
	ID                        uuid.UUID `json:"id"`
	TenantID                  uuid.UUID `json:"tenant_id"`
	Label                     string    `json:"label"`
	PhoneNumber               string    `json:"phone_number"`
	IsActive                  bool      `json:"is_active"`
	ReceivesDailySummary      bool      `json:"receives_daily_summary"`
	ReceivesLowStockAlerts    bool      `json:"receives_low_stock_alerts"`
	ReceivesDeviceAlerts      bool      `json:"receives_device_alerts"`
	ReceivesSubscriptionAlerts bool     `json:"receives_subscription_alerts"`
	CreatedAt                 time.Time `json:"created_at"`
	UpdatedAt                 time.Time `json:"updated_at"`
}

type WhatsAppReportSettings struct {
	ID                       uuid.UUID `json:"id"`
	TenantID                 uuid.UUID `json:"tenant_id"`
	DailySummaryEnabled      bool      `json:"daily_summary_enabled"`
	DailySummaryTime         *string   `json:"daily_summary_time"` // "18:00" format
	LowStockAlertsEnabled    bool      `json:"low_stock_alerts_enabled"`
	DeviceAlertsEnabled      bool      `json:"device_alerts_enabled"`
	SubscriptionAlertsEnabled bool     `json:"subscription_alerts_enabled"`
	CreatedAt                time.Time `json:"created_at"`
	UpdatedAt                time.Time `json:"updated_at"`
}

type MessageType string

const (
	MsgTestMessage       MessageType = "test_message"
	MsgDailySummary      MessageType = "daily_summary"
	MsgLowStockAlert     MessageType = "low_stock_alert"
	MsgDeviceAlert       MessageType = "device_alert"
	MsgSubscriptionAlert MessageType = "subscription_alert"
)

type OutboundMessage struct {
	ID                uuid.UUID       `json:"id"`
	TenantID          uuid.UUID       `json:"tenant_id"`
	Channel           string          `json:"channel"`
	MessageType       MessageType     `json:"message_type"`
	RecipientPhone    string          `json:"recipient_phone"`
	PayloadJSON       json.RawMessage `json:"payload"`
	Provider          string          `json:"provider"`
	ProviderMessageID string          `json:"provider_message_id"`
	Status            string          `json:"status"` // pending, sent, failed
	ErrorMessage      string          `json:"error_message"`
	CreatedAt         time.Time       `json:"created_at"`
	SentAt            *time.Time      `json:"sent_at"`
}
