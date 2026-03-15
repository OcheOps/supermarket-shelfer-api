package handlers

import (
	"net/http"
	"time"

	"github.com/supermarket-shelfer/shelfer-api/internal/http/middleware"
	"github.com/supermarket-shelfer/shelfer-api/internal/http/response"
	"github.com/supermarket-shelfer/shelfer-api/internal/service"
)

type SaleHandler struct {
	saleService *service.SaleService
}

func NewSaleHandler(saleService *service.SaleService) *SaleHandler {
	return &SaleHandler{saleService: saleService}
}

func (h *SaleHandler) List(w http.ResponseWriter, r *http.Request) {
	tenantID := middleware.TenantIDFromContext(r.Context())
	params := paginationFromRequest(r)

	sales, total, err := h.saleService.List(r.Context(), tenantID, params)
	if err != nil {
		handleServiceError(w, err)
		return
	}

	response.Paginated(w, http.StatusOK, sales, params.Page, params.PerPage, total)
}

func (h *SaleHandler) DailySummary(w http.ResponseWriter, r *http.Request) {
	tenantID := middleware.TenantIDFromContext(r.Context())

	fromStr := r.URL.Query().Get("from")
	toStr := r.URL.Query().Get("to")

	now := time.Now().UTC()
	from := now.Truncate(24 * time.Hour).AddDate(0, 0, -30)
	to := now

	if fromStr != "" {
		if t, err := time.Parse("2006-01-02", fromStr); err == nil {
			from = t
		}
	}
	if toStr != "" {
		if t, err := time.Parse("2006-01-02", toStr); err == nil {
			to = t.Add(24 * time.Hour)
		}
	}

	summaries, err := h.saleService.DailySummary(r.Context(), tenantID, from, to)
	if err != nil {
		handleServiceError(w, err)
		return
	}

	response.JSON(w, http.StatusOK, summaries)
}
