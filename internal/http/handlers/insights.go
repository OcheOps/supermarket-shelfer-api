package handlers

import (
	"net/http"
	"strconv"

	"github.com/supermarket-shelfer/shelfer-api/internal/http/middleware"
	"github.com/supermarket-shelfer/shelfer-api/internal/http/response"
	"github.com/supermarket-shelfer/shelfer-api/internal/service"
	"github.com/supermarket-shelfer/shelfer-api/internal/types"
)

type InsightsHandler struct {
	insights *service.InsightsService
}

func NewInsightsHandler(insights *service.InsightsService) *InsightsHandler {
	return &InsightsHandler{insights: insights}
}

func (h *InsightsHandler) QuickSearch(w http.ResponseWriter, r *http.Request) {
	tenantID := middleware.TenantIDFromContext(r.Context())
	query := r.URL.Query().Get("q")

	results, err := h.insights.QuickSearch(r.Context(), tenantID, query)
	if err != nil {
		handleServiceError(w, err)
		return
	}

	response.JSON(w, http.StatusOK, results)
}

func (h *InsightsHandler) LowStock(w http.ResponseWriter, r *http.Request) {
	tenantID := middleware.TenantIDFromContext(r.Context())
	params := paginationFromRequest(r)

	items, total, err := h.insights.GetLowStock(r.Context(), tenantID, params)
	if err != nil {
		handleServiceError(w, err)
		return
	}

	response.Paginated(w, http.StatusOK, items, params.Page, params.PerPage, total)
}

func (h *InsightsHandler) DeadStock(w http.ResponseWriter, r *http.Request) {
	tenantID := middleware.TenantIDFromContext(r.Context())
	params := paginationFromRequest(r)

	days := 30
	if d := r.URL.Query().Get("days"); d != "" {
		if n, err := strconv.Atoi(d); err == nil && n > 0 {
			days = n
		}
	}

	items, total, err := h.insights.GetDeadStock(r.Context(), tenantID, days, params)
	if err != nil {
		handleServiceError(w, err)
		return
	}

	response.Paginated(w, http.StatusOK, items, params.Page, params.PerPage, total)
}

func (h *InsightsHandler) BranchComparison(w http.ResponseWriter, r *http.Request) {
	tenantID := middleware.TenantIDFromContext(r.Context())
	from := r.URL.Query().Get("from")
	to := r.URL.Query().Get("to")

	if from == "" || to == "" {
		response.Err(w, http.StatusBadRequest, types.CodeBadRequest, "from and to date parameters are required")
		return
	}

	results, err := h.insights.GetBranchComparison(r.Context(), tenantID, from, to)
	if err != nil {
		handleServiceError(w, err)
		return
	}

	response.JSON(w, http.StatusOK, results)
}
