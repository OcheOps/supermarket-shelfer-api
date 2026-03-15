package handlers

import (
	"net/http"

	"github.com/supermarket-shelfer/shelfer-api/internal/http/middleware"
	"github.com/supermarket-shelfer/shelfer-api/internal/http/response"
	"github.com/supermarket-shelfer/shelfer-api/internal/service"
	"github.com/supermarket-shelfer/shelfer-api/internal/types"
)

type TenantHandler struct {
	tenantService *service.TenantService
}

func NewTenantHandler(tenantService *service.TenantService) *TenantHandler {
	return &TenantHandler{tenantService: tenantService}
}

func (h *TenantHandler) Create(w http.ResponseWriter, r *http.Request) {
	var req service.CreateTenantRequest
	if err := decodeJSON(r, &req); err != nil {
		response.Err(w, http.StatusBadRequest, types.CodeBadRequest, "invalid request body")
		return
	}

	if req.Name == "" || req.OwnerName == "" || req.OwnerEmail == "" || req.OwnerPassword == "" {
		response.Err(w, http.StatusBadRequest, types.CodeBadRequest, "name, owner_name, owner_email, and owner_password are required")
		return
	}

	if len(req.OwnerPassword) < 8 {
		response.Err(w, http.StatusBadRequest, types.CodeBadRequest, "password must be at least 8 characters")
		return
	}

	resp, err := h.tenantService.Create(r.Context(), req)
	if err != nil {
		handleServiceError(w, err)
		return
	}

	response.JSON(w, http.StatusCreated, resp)
}

func (h *TenantHandler) GetByID(w http.ResponseWriter, r *http.Request) {
	tenantID := middleware.TenantIDFromContext(r.Context())

	tenant, err := h.tenantService.GetByID(r.Context(), tenantID)
	if err != nil {
		handleServiceError(w, err)
		return
	}

	response.JSON(w, http.StatusOK, tenant)
}
