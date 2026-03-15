package handlers

import (
	"net/http"

	"github.com/google/uuid"
	"github.com/supermarket-shelfer/shelfer-api/internal/http/middleware"
	"github.com/supermarket-shelfer/shelfer-api/internal/http/response"
	"github.com/supermarket-shelfer/shelfer-api/internal/service"
	"github.com/supermarket-shelfer/shelfer-api/internal/types"
)

type SyncHandler struct {
	syncService *service.SyncService
}

func NewSyncHandler(syncService *service.SyncService) *SyncHandler {
	return &SyncHandler{syncService: syncService}
}

type syncBatchHTTPRequest struct {
	DeviceID uuid.UUID                `json:"device_id"`
	Events   []service.SyncEventInput `json:"events"`
}

func (h *SyncHandler) IngestEvents(w http.ResponseWriter, r *http.Request) {
	var httpReq syncBatchHTTPRequest
	if err := decodeJSON(r, &httpReq); err != nil {
		response.Err(w, http.StatusBadRequest, types.CodeBadRequest, "invalid request body")
		return
	}

	tenantID := middleware.TenantIDFromContext(r.Context())

	if httpReq.DeviceID == uuid.Nil {
		response.Err(w, http.StatusBadRequest, types.CodeBadRequest, "device_id is required")
		return
	}

	if len(httpReq.Events) == 0 {
		response.Err(w, http.StatusBadRequest, types.CodeBadRequest, "events array must not be empty")
		return
	}

	device, err := h.syncService.ValidateDevice(r.Context(), tenantID, httpReq.DeviceID)
	if err != nil {
		handleServiceError(w, err)
		return
	}

	req := service.SyncBatchRequest{
		TenantID: tenantID,
		BranchID: device.BranchID,
		DeviceID: device.ID,
		Events:   httpReq.Events,
	}

	resp, err := h.syncService.ProcessBatch(r.Context(), req)
	if err != nil {
		handleServiceError(w, err)
		return
	}

	response.JSON(w, http.StatusOK, resp)
}
