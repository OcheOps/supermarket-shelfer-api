package handlers

import (
	"net/http"

	"github.com/supermarket-shelfer/shelfer-api/internal/http/response"
	"github.com/supermarket-shelfer/shelfer-api/internal/repository"
	"github.com/supermarket-shelfer/shelfer-api/internal/service"
	"github.com/supermarket-shelfer/shelfer-api/internal/types"
)

type AdminHandler struct {
	admin *service.AdminService
}

func NewAdminHandler(admin *service.AdminService) *AdminHandler {
	return &AdminHandler{admin: admin}
}

func (h *AdminHandler) Overview(w http.ResponseWriter, r *http.Request) {
	overview, err := h.admin.GetOverview(r.Context())
	if err != nil {
		handleServiceError(w, err)
		return
	}
	response.JSON(w, http.StatusOK, overview)
}

func (h *AdminHandler) ListTenants(w http.ResponseWriter, r *http.Request) {
	params := paginationFromRequest(r)
	filter := repository.TenantListFilter{
		Search: r.URL.Query().Get("search"),
		Tier:   r.URL.Query().Get("tier"),
		Status: r.URL.Query().Get("status"),
	}

	tenants, total, err := h.admin.ListTenants(r.Context(), filter, params)
	if err != nil {
		handleServiceError(w, err)
		return
	}

	response.Paginated(w, http.StatusOK, tenants, params.Page, params.PerPage, total)
}

func (h *AdminHandler) GetTenantDetail(w http.ResponseWriter, r *http.Request) {
	tenantID, err := urlParamUUID(r, "id")
	if err != nil {
		response.Err(w, http.StatusBadRequest, types.CodeBadRequest, "invalid tenant id")
		return
	}

	detail, err := h.admin.GetTenantDetail(r.Context(), tenantID)
	if err != nil {
		handleServiceError(w, err)
		return
	}

	response.JSON(w, http.StatusOK, detail)
}

func (h *AdminHandler) ListDevices(w http.ResponseWriter, r *http.Request) {
	params := paginationFromRequest(r)
	filter := repository.AdminDeviceFilter{
		TenantID: r.URL.Query().Get("tenant_id"),
	}
	if v := r.URL.Query().Get("active"); v == "true" {
		b := true
		filter.IsActive = &b
	} else if v == "false" {
		b := false
		filter.IsActive = &b
	}

	devices, total, err := h.admin.ListDevices(r.Context(), filter, params)
	if err != nil {
		handleServiceError(w, err)
		return
	}

	response.Paginated(w, http.StatusOK, devices, params.Page, params.PerPage, total)
}

func (h *AdminHandler) ListSyncEvents(w http.ResponseWriter, r *http.Request) {
	params := paginationFromRequest(r)
	filter := repository.AdminSyncFilter{
		TenantID:  r.URL.Query().Get("tenant_id"),
		Status:    r.URL.Query().Get("status"),
		EventType: r.URL.Query().Get("event_type"),
	}

	events, total, err := h.admin.ListSyncEvents(r.Context(), filter, params)
	if err != nil {
		handleServiceError(w, err)
		return
	}

	response.Paginated(w, http.StatusOK, events, params.Page, params.PerPage, total)
}
