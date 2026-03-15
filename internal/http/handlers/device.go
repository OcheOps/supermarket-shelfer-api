package handlers

import (
	"net/http"

	"github.com/google/uuid"
	"github.com/supermarket-shelfer/shelfer-api/internal/http/middleware"
	"github.com/supermarket-shelfer/shelfer-api/internal/http/response"
	"github.com/supermarket-shelfer/shelfer-api/internal/service"
	"github.com/supermarket-shelfer/shelfer-api/internal/types"
)

type DeviceHandler struct {
	deviceService *service.DeviceService
}

func NewDeviceHandler(deviceService *service.DeviceService) *DeviceHandler {
	return &DeviceHandler{deviceService: deviceService}
}

func (h *DeviceHandler) Register(w http.ResponseWriter, r *http.Request) {
	var req service.RegisterDeviceRequest
	if err := decodeJSON(r, &req); err != nil {
		response.Err(w, http.StatusBadRequest, types.CodeBadRequest, "invalid request body")
		return
	}

	req.TenantID = middleware.TenantIDFromContext(r.Context())
	req.ActorID = middleware.UserIDFromContext(r.Context())

	if req.DeviceCode == "" {
		response.Err(w, http.StatusBadRequest, types.CodeBadRequest, "device_code is required")
		return
	}

	device, err := h.deviceService.Register(r.Context(), req)
	if err != nil {
		handleServiceError(w, err)
		return
	}

	response.JSON(w, http.StatusCreated, device)
}

func (h *DeviceHandler) Heartbeat(w http.ResponseWriter, r *http.Request) {
	var req service.HeartbeatRequest
	if err := decodeJSON(r, &req); err != nil {
		response.Err(w, http.StatusBadRequest, types.CodeBadRequest, "invalid request body")
		return
	}

	req.TenantID = middleware.TenantIDFromContext(r.Context())

	if req.DeviceCode == "" {
		response.Err(w, http.StatusBadRequest, types.CodeBadRequest, "device_code is required")
		return
	}

	if err := h.deviceService.Heartbeat(r.Context(), req); err != nil {
		handleServiceError(w, err)
		return
	}

	response.JSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (h *DeviceHandler) List(w http.ResponseWriter, r *http.Request) {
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

	devices, total, err := h.deviceService.ListByBranch(r.Context(), tenantID, branchID, params)
	if err != nil {
		handleServiceError(w, err)
		return
	}

	response.Paginated(w, http.StatusOK, devices, params.Page, params.PerPage, total)
}

func (h *DeviceHandler) Deactivate(w http.ResponseWriter, r *http.Request) {
	deviceID, err := urlParamUUID(r, "id")
	if err != nil {
		response.Err(w, http.StatusBadRequest, types.CodeBadRequest, "invalid device id")
		return
	}

	tenantID := middleware.TenantIDFromContext(r.Context())
	actorID := middleware.UserIDFromContext(r.Context())

	if err := h.deviceService.Deactivate(r.Context(), tenantID, actorID, deviceID); err != nil {
		handleServiceError(w, err)
		return
	}

	response.JSON(w, http.StatusOK, map[string]string{"status": "deactivated"})
}
