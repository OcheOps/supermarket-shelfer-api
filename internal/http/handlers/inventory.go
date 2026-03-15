package handlers

import (
	"net/http"

	"github.com/google/uuid"
	"github.com/supermarket-shelfer/shelfer-api/internal/http/middleware"
	"github.com/supermarket-shelfer/shelfer-api/internal/http/response"
	"github.com/supermarket-shelfer/shelfer-api/internal/service"
	"github.com/supermarket-shelfer/shelfer-api/internal/types"
)

type InventoryHandler struct {
	inventoryService *service.InventoryService
}

func NewInventoryHandler(inventoryService *service.InventoryService) *InventoryHandler {
	return &InventoryHandler{inventoryService: inventoryService}
}

func (h *InventoryHandler) List(w http.ResponseWriter, r *http.Request) {
	tenantID := middleware.TenantIDFromContext(r.Context())
	params := paginationFromRequest(r)

	branchIDStr := r.URL.Query().Get("branch_id")
	if branchIDStr == "" {
		response.Err(w, http.StatusBadRequest, types.CodeBadRequest, "branch_id query parameter is required")
		return
	}

	branchID, err := uuid.Parse(branchIDStr)
	if err != nil {
		response.Err(w, http.StatusBadRequest, types.CodeBadRequest, "invalid branch_id")
		return
	}

	items, total, err := h.inventoryService.ListByBranch(r.Context(), tenantID, branchID, params)
	if err != nil {
		handleServiceError(w, err)
		return
	}

	response.Paginated(w, http.StatusOK, items, params.Page, params.PerPage, total)
}

func (h *InventoryHandler) Adjust(w http.ResponseWriter, r *http.Request) {
	var req service.AdjustInventoryRequest
	if err := decodeJSON(r, &req); err != nil {
		response.Err(w, http.StatusBadRequest, types.CodeBadRequest, "invalid request body")
		return
	}

	req.TenantID = middleware.TenantIDFromContext(r.Context())
	req.ActorID = middleware.UserIDFromContext(r.Context())

	if req.BranchID == uuid.Nil || req.ProductID == uuid.Nil || req.Delta == 0 {
		response.Err(w, http.StatusBadRequest, types.CodeBadRequest, "branch_id, product_id, and non-zero delta are required")
		return
	}

	newQty, err := h.inventoryService.Adjust(r.Context(), req)
	if err != nil {
		handleServiceError(w, err)
		return
	}

	response.JSON(w, http.StatusOK, map[string]any{"quantity_on_hand": newQty})
}
