package service

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"

	"github.com/google/uuid"
	waprovider "github.com/supermarket-shelfer/shelfer-api/internal/integrations/whatsapp"
	"github.com/supermarket-shelfer/shelfer-api/internal/domain"
	"github.com/supermarket-shelfer/shelfer-api/internal/platform/id"
	"github.com/supermarket-shelfer/shelfer-api/internal/platform/timeutil"
	"github.com/supermarket-shelfer/shelfer-api/internal/repository"
	"github.com/supermarket-shelfer/shelfer-api/internal/types"
)

type ReceiptService struct {
	sales    *repository.SaleRepository
	whatsapp *repository.WhatsAppRepository
	provider waprovider.Provider
	log      *slog.Logger
}

func NewReceiptService(
	sales *repository.SaleRepository,
	whatsapp *repository.WhatsAppRepository,
	provider waprovider.Provider,
	log *slog.Logger,
) *ReceiptService {
	return &ReceiptService{sales: sales, whatsapp: whatsapp, provider: provider, log: log}
}

type SendReceiptInput struct {
	TenantID      uuid.UUID `json:"-"`
	ActorID       uuid.UUID `json:"-"`
	SaleRef       string    `json:"sale_ref"`
	CustomerPhone string    `json:"customer_phone"`
}

type SendReceiptResult struct {
	Status    string `json:"status"` // sent, failed
	MessageID string `json:"message_id,omitempty"`
	Error     string `json:"error,omitempty"`
}

func (s *ReceiptService) Send(ctx context.Context, req SendReceiptInput) (*SendReceiptResult, error) {
	if req.SaleRef == "" {
		return nil, fmt.Errorf("%w: sale_ref is required", types.ErrInvalidInput)
	}
	if req.CustomerPhone == "" {
		return nil, fmt.Errorf("%w: customer_phone is required", types.ErrInvalidInput)
	}
	if len(req.CustomerPhone) < 10 || len(req.CustomerPhone) > 20 {
		return nil, fmt.Errorf("%w: invalid phone number", types.ErrInvalidInput)
	}

	// Look up the sale by external ref within the tenant
	sale, err := s.sales.GetByExternalRef(ctx, req.TenantID, req.SaleRef)
	if err != nil {
		return nil, fmt.Errorf("%w: sale not found", types.ErrNotFound)
	}

	// Check WhatsApp is configured for this tenant
	cfg, _ := s.whatsapp.GetConfig(ctx, req.TenantID)
	if cfg == nil || !cfg.Enabled {
		return &SendReceiptResult{Status: "failed", Error: "WhatsApp not configured"}, nil
	}

	// Build receipt message
	body := fmt.Sprintf("Receipt from your store\nRef: %s\nAmount: %.0f\nPayment: %s\nThank you!",
		sale.ExternalSaleRef, sale.TotalAmount, sale.PaymentMethod)

	// Attempt send
	now := timeutil.Now()
	msg := &domain.OutboundMessage{
		ID: id.New(), TenantID: req.TenantID, Channel: "whatsapp",
		MessageType: "receipt", RecipientPhone: req.CustomerPhone,
		PayloadJSON: mustJSON(map[string]string{"sale_ref": req.SaleRef, "body": body}),
		Provider: s.provider.Name(), Status: "pending", CreatedAt: now,
	}

	providerMsgID, sendErr := s.provider.SendText(ctx, req.CustomerPhone, body)
	if sendErr != nil {
		msg.Status = "failed"
		msg.ErrorMessage = sendErr.Error()
		s.whatsapp.CreateOutboundMessage(ctx, msg)
		s.log.Error("receipt send failed", "sale_ref", req.SaleRef, "error", sendErr)
		return &SendReceiptResult{Status: "failed", Error: "send failed"}, nil
	}

	msg.Status = "sent"
	msg.ProviderMessageID = providerMsgID
	msg.SentAt = &now
	s.whatsapp.CreateOutboundMessage(ctx, msg)

	s.log.Info("receipt sent", "sale_ref", req.SaleRef, "phone", req.CustomerPhone)
	return &SendReceiptResult{Status: "sent", MessageID: providerMsgID}, nil
}

func mustJSON(v any) json.RawMessage {
	b, _ := json.Marshal(v)
	return b
}
