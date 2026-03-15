package handlers

import (
	"net/http"

	"github.com/supermarket-shelfer/shelfer-api/internal/http/middleware"
	"github.com/supermarket-shelfer/shelfer-api/internal/http/response"
	"github.com/supermarket-shelfer/shelfer-api/internal/service"
	"github.com/supermarket-shelfer/shelfer-api/internal/types"
)

type BranchHandler struct {
	branchService *service.BranchService
}

func NewBranchHandler(branchService *service.BranchService) *BranchHandler {
	return &BranchHandler{branchService: branchService}
}

func (h *BranchHandler) Create(w http.ResponseWriter, r *http.Request) {
	var req service.CreateBranchRequest
	if err := decodeJSON(r, &req); err != nil {
		response.Err(w, http.StatusBadRequest, types.CodeBadRequest, "invalid request body")
		return
	}

	req.TenantID = middleware.TenantIDFromContext(r.Context())
	req.ActorID = middleware.UserIDFromContext(r.Context())

	if req.Name == "" || req.Code == "" {
		response.Err(w, http.StatusBadRequest, types.CodeBadRequest, "name and code are required")
		return
	}

	branch, err := h.branchService.Create(r.Context(), req)
	if err != nil {
		handleServiceError(w, err)
		return
	}

	response.JSON(w, http.StatusCreated, branch)
}

func (h *BranchHandler) GetByID(w http.ResponseWriter, r *http.Request) {
	tenantID := middleware.TenantIDFromContext(r.Context())
	branchID, err := urlParamUUID(r, "id")
	if err != nil {
		response.Err(w, http.StatusBadRequest, types.CodeBadRequest, "invalid branch id")
		return
	}

	branch, err := h.branchService.GetByID(r.Context(), tenantID, branchID)
	if err != nil {
		handleServiceError(w, err)
		return
	}

	response.JSON(w, http.StatusOK, branch)
}

func (h *BranchHandler) List(w http.ResponseWriter, r *http.Request) {
	tenantID := middleware.TenantIDFromContext(r.Context())
	params := paginationFromRequest(r)
	activeOnly := r.URL.Query().Get("include_inactive") != "true"

	branches, total, err := h.branchService.List(r.Context(), tenantID, activeOnly, params)
	if err != nil {
		handleServiceError(w, err)
		return
	}

	response.Paginated(w, http.StatusOK, branches, params.Page, params.PerPage, total)
}

func (h *BranchHandler) Deactivate(w http.ResponseWriter, r *http.Request) {
	branchID, err := urlParamUUID(r, "id")
	if err != nil {
		response.Err(w, http.StatusBadRequest, types.CodeBadRequest, "invalid branch id")
		return
	}

	tenantID := middleware.TenantIDFromContext(r.Context())
	actorID := middleware.UserIDFromContext(r.Context())

	if err := h.branchService.Deactivate(r.Context(), tenantID, actorID, branchID); err != nil {
		handleServiceError(w, err)
		return
	}

	response.JSON(w, http.StatusOK, map[string]string{"status": "deactivated"})
}
