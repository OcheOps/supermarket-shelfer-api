package handlers

import (
	"fmt"
	"net/http"
	"time"

	"github.com/google/uuid"
	"github.com/supermarket-shelfer/shelfer-api/internal/http/middleware"
	"github.com/supermarket-shelfer/shelfer-api/internal/http/response"
	"github.com/supermarket-shelfer/shelfer-api/internal/service"
	"github.com/supermarket-shelfer/shelfer-api/internal/types"
)

type WhatsAppHandler struct {
	wa    *service.WhatsAppService
	sales *service.SaleService
}

func NewWhatsAppHandler(wa *service.WhatsAppService, sales *service.SaleService) *WhatsAppHandler {
	return &WhatsAppHandler{wa: wa, sales: sales}
}

func (h *WhatsAppHandler) GetConfig(w http.ResponseWriter, r *http.Request) {
	tenantID := middleware.TenantIDFromContext(r.Context())

	summary, err := h.wa.GetSummary(r.Context(), tenantID)
	if err != nil {
		handleServiceError(w, err)
		return
	}

	response.JSON(w, http.StatusOK, summary)
}

func (h *WhatsAppHandler) UpdateConfig(w http.ResponseWriter, r *http.Request) {
	var req service.UpdateConfigInput
	if err := decodeJSON(r, &req); err != nil {
		response.Err(w, http.StatusBadRequest, types.CodeBadRequest, "invalid request body")
		return
	}

	req.TenantID = middleware.TenantIDFromContext(r.Context())
	req.ActorID = middleware.UserIDFromContext(r.Context())

	cfg, err := h.wa.UpdateConfig(r.Context(), req)
	if err != nil {
		handleServiceError(w, err)
		return
	}

	response.JSON(w, http.StatusOK, cfg)
}

func (h *WhatsAppHandler) AddRecipient(w http.ResponseWriter, r *http.Request) {
	var req service.AddRecipientInput
	if err := decodeJSON(r, &req); err != nil {
		response.Err(w, http.StatusBadRequest, types.CodeBadRequest, "invalid request body")
		return
	}

	req.TenantID = middleware.TenantIDFromContext(r.Context())
	req.ActorID = middleware.UserIDFromContext(r.Context())

	rec, err := h.wa.AddRecipient(r.Context(), req)
	if err != nil {
		handleServiceError(w, err)
		return
	}

	response.JSON(w, http.StatusCreated, rec)
}

func (h *WhatsAppHandler) ListRecipients(w http.ResponseWriter, r *http.Request) {
	tenantID := middleware.TenantIDFromContext(r.Context())

	recipients, err := h.wa.ListRecipients(r.Context(), tenantID)
	if err != nil {
		handleServiceError(w, err)
		return
	}

	response.JSON(w, http.StatusOK, recipients)
}

func (h *WhatsAppHandler) UpdateRecipient(w http.ResponseWriter, r *http.Request) {
	recipientID, err := urlParamUUID(r, "id")
	if err != nil {
		response.Err(w, http.StatusBadRequest, types.CodeBadRequest, "invalid recipient id")
		return
	}

	var req service.UpdateRecipientInput
	if err := decodeJSON(r, &req); err != nil {
		response.Err(w, http.StatusBadRequest, types.CodeBadRequest, "invalid request body")
		return
	}

	req.TenantID = middleware.TenantIDFromContext(r.Context())
	req.ActorID = middleware.UserIDFromContext(r.Context())
	req.RecipientID = recipientID

	rec, err := h.wa.UpdateRecipient(r.Context(), req)
	if err != nil {
		handleServiceError(w, err)
		return
	}

	response.JSON(w, http.StatusOK, rec)
}

func (h *WhatsAppHandler) DeactivateRecipient(w http.ResponseWriter, r *http.Request) {
	recipientID, err := urlParamUUID(r, "id")
	if err != nil {
		response.Err(w, http.StatusBadRequest, types.CodeBadRequest, "invalid recipient id")
		return
	}

	tenantID := middleware.TenantIDFromContext(r.Context())
	actorID := middleware.UserIDFromContext(r.Context())

	if err := h.wa.DeactivateRecipient(r.Context(), tenantID, actorID, recipientID); err != nil {
		handleServiceError(w, err)
		return
	}

	response.JSON(w, http.StatusOK, map[string]string{"status": "deactivated"})
}

func (h *WhatsAppHandler) UpdateReportSettings(w http.ResponseWriter, r *http.Request) {
	var req service.UpdateReportSettingsInput
	if err := decodeJSON(r, &req); err != nil {
		response.Err(w, http.StatusBadRequest, types.CodeBadRequest, "invalid request body")
		return
	}

	req.TenantID = middleware.TenantIDFromContext(r.Context())
	req.ActorID = middleware.UserIDFromContext(r.Context())

	settings, err := h.wa.UpdateReportSettings(r.Context(), req)
	if err != nil {
		handleServiceError(w, err)
		return
	}

	response.JSON(w, http.StatusOK, settings)
}

func (h *WhatsAppHandler) TestSend(w http.ResponseWriter, r *http.Request) {
	var req service.TestSendInput
	if err := decodeJSON(r, &req); err != nil {
		response.Err(w, http.StatusBadRequest, types.CodeBadRequest, "invalid request body")
		return
	}

	req.TenantID = middleware.TenantIDFromContext(r.Context())
	req.ActorID = middleware.UserIDFromContext(r.Context())

	msg, err := h.wa.TestSend(r.Context(), req)
	if err != nil {
		handleServiceError(w, err)
		return
	}

	response.JSON(w, http.StatusOK, msg)
}

func (h *WhatsAppHandler) SendSummaryNow(w http.ResponseWriter, r *http.Request) {
	tenantID := middleware.TenantIDFromContext(r.Context())

	// Get today's actual sales data
	now := time.Now().UTC()
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC)
	tomorrow := today.Add(24 * time.Hour)

	summary, _ := h.sales.DailySummary(r.Context(), tenantID, today, tomorrow)
	totalSales := 0
	totalRevenue := 0.0
	if len(summary) > 0 {
		totalSales = summary[0].TotalSales
		totalRevenue = summary[0].TotalRevenue
	}

	msg := fmt.Sprintf("📊 Daily Sales Summary\n\n💰 Revenue: ₦%.0f\n🛒 Transactions: %d\n📅 %s\n\n— Shelfer OS",
		totalRevenue, totalSales, today.Format("Mon, 02 Jan 2006"))

	result, err := h.wa.SendSummaryNow(r.Context(), tenantID, msg)
	if err != nil {
		handleServiceError(w, err)
		return
	}
	response.JSON(w, http.StatusOK, result)
}

// --- Admin ---

func (h *WhatsAppHandler) AdminListConfigs(w http.ResponseWriter, r *http.Request) {
	params := paginationFromRequest(r)

	configs, total, err := h.wa.AdminListConfigs(r.Context(), params)
	if err != nil {
		handleServiceError(w, err)
		return
	}

	response.Paginated(w, http.StatusOK, configs, params.Page, params.PerPage, total)
}

func (h *WhatsAppHandler) AdminListMessages(w http.ResponseWriter, r *http.Request) {
	params := paginationFromRequest(r)
	statusFilter := r.URL.Query().Get("status")

	var tenantID *uuid.UUID
	if tid := r.URL.Query().Get("tenant_id"); tid != "" {
		if parsed, err := uuid.Parse(tid); err == nil {
			tenantID = &parsed
		}
	}

	messages, total, err := h.wa.AdminListMessages(r.Context(), tenantID, statusFilter, params)
	if err != nil {
		handleServiceError(w, err)
		return
	}

	response.Paginated(w, http.StatusOK, messages, params.Page, params.PerPage, total)
}
